// Package tokenverify 提供 JWT 验签与 claims 标准化。
package tokenverify

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/jwks"
)

var (
	ErrInvalidToken = errors.New("auth: invalid token")
	ErrExpiredToken = errors.New("auth: expired token")
)

// Claims 是业务云消费的标准身份信息。
type Claims struct {
	Subject     string
	Issuer      string
	Audience    []string
	ExpiresAt   time.Time
	IssuedAt    time.Time
	ID          string
	Roles       []string
	Permissions []string
	Raw         map[string]any
}

// Config 汇总 token 验签配置。
type Config struct {
	HMACSecret      string
	StaticPublicJWK string
	StaticPublicPEM string
	JWKSURL         string
	JWKSCacheTTL    time.Duration
	Issuer          string
	Audience        string
	Now             func() time.Time
}

// Verifier 校验 RS256 身份云 token 与 HS256 服务间 token。
type Verifier struct {
	hmacSecret []byte
	providers  []jwks.Provider
	issuer     string
	audience   string
	now        func() time.Time
}

// New 创建 Verifier。
func New(cfg Config) (*Verifier, error) {
	v := &Verifier{
		hmacSecret: []byte(strings.TrimSpace(cfg.HMACSecret)),
		issuer:     strings.TrimSpace(cfg.Issuer),
		audience:   strings.TrimSpace(cfg.Audience),
		now:        cfg.Now,
	}
	if v.now == nil {
		v.now = time.Now
	}
	if strings.TrimSpace(cfg.StaticPublicJWK) != "" {
		keys, err := jwks.ParseJWKSet(cfg.StaticPublicJWK)
		if err != nil {
			return nil, err
		}
		v.providers = append(v.providers, jwks.NewStaticProvider(keys))
	}
	if strings.TrimSpace(cfg.StaticPublicPEM) != "" {
		key, err := jwks.ParseRSAPublicPEM(cfg.StaticPublicPEM)
		if err != nil {
			return nil, err
		}
		v.providers = append(v.providers, jwks.NewStaticProvider([]jwks.Key{key}))
	}
	if strings.TrimSpace(cfg.JWKSURL) != "" {
		v.providers = append(v.providers, jwks.NewCachedProvider(cfg.JWKSURL, cfg.JWKSCacheTTL, nil))
	}
	return v, nil
}

// Verify 校验 token 并返回标准 claims。
func (v *Verifier) Verify(ctx context.Context, raw string) (*Claims, error) {
	token := strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	headerBytes, err := decode(parts[0])
	if err != nil {
		return nil, ErrInvalidToken
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, ErrInvalidToken
	}
	unsigned := parts[0] + "." + parts[1]
	sig, err := decode(parts[2])
	if err != nil {
		return nil, ErrInvalidToken
	}
	switch header.Alg {
	case "HS256":
		if len(v.hmacSecret) == 0 {
			return nil, ErrInvalidToken
		}
		want := signHS256(unsigned, v.hmacSecret)
		if !hmac.Equal(sig, want) {
			return nil, ErrInvalidToken
		}
	case "RS256":
		if err := v.verifyRS256(ctx, header.Kid, unsigned, sig); err != nil {
			return nil, err
		}
	default:
		return nil, ErrInvalidToken
	}
	claims, err := ParseClaims(parts[1])
	if err != nil {
		return nil, err
	}
	if claims.ExpiresAt.IsZero() || !claims.ExpiresAt.After(v.now()) {
		return nil, ErrExpiredToken
	}
	if v.issuer != "" && claims.Issuer != v.issuer {
		return nil, ErrInvalidToken
	}
	if v.audience != "" && !contains(claims.Audience, v.audience) {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func (v *Verifier) verifyRS256(ctx context.Context, kid, unsigned string, sig []byte) error {
	if len(v.providers) == 0 {
		return ErrInvalidToken
	}
	sum := sha256.Sum256([]byte(unsigned))
	for _, provider := range v.providers {
		keys, err := provider.Keys(ctx)
		if err != nil {
			continue
		}
		for _, key := range keys {
			if key.Public == nil {
				continue
			}
			if kid != "" && key.KeyID != "" && kid != key.KeyID {
				continue
			}
			if rsa.VerifyPKCS1v15(key.Public, crypto.SHA256, sum[:], sig) == nil {
				return nil
			}
		}
	}
	return ErrInvalidToken
}

// ParseClaims 从 JWT payload 部分解析并标准化 claims。
func ParseClaims(payloadPart string) (*Claims, error) {
	payloadBytes, err := decode(payloadPart)
	if err != nil {
		return nil, ErrInvalidToken
	}
	dec := json.NewDecoder(bytes.NewReader(payloadBytes))
	dec.UseNumber()
	var payload map[string]any
	if err := dec.Decode(&payload); err != nil {
		return nil, ErrInvalidToken
	}
	sub := firstString(payload, "sub", "user_id", "customer_id")
	if sub == "" {
		return nil, ErrInvalidToken
	}
	exp, ok := unixClaim(payload["exp"])
	if !ok {
		return nil, ErrInvalidToken
	}
	iat, _ := unixClaim(payload["iat"])
	return &Claims{
		Subject:     sub,
		Issuer:      stringClaim(payload["iss"]),
		Audience:    audienceClaim(payload["aud"]),
		ExpiresAt:   exp,
		IssuedAt:    iat,
		ID:          stringClaim(payload["jti"]),
		Roles:       stringSliceClaim(payload["roles"]),
		Permissions: stringSliceClaim(payload["permissions"]),
		Raw:         payload,
	}, nil
}

func firstString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if s := stringClaim(m[key]); s != "" {
			return s
		}
	}
	return ""
}

func stringClaim(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func audienceClaim(v any) []string {
	if s := stringClaim(v); s != "" {
		return []string{s}
	}
	return stringSliceClaim(v)
}

func stringSliceClaim(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s := stringClaim(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		fields := strings.Fields(x)
		if len(fields) > 0 {
			return fields
		}
	}
	return nil
}

func unixClaim(v any) (time.Time, bool) {
	switch x := v.(type) {
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return time.Time{}, false
		}
		return time.Unix(n, 0), true
	case float64:
		return time.Unix(int64(x), 0), true
	}
	return time.Time{}, false
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func decode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(s)
}

func signHS256(unsigned string, key []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(unsigned))
	return mac.Sum(nil)
}
