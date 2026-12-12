// Package servicetoken 签发 resource server 内部服务间凭据。
package servicetoken

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidInput = errors.New("servicetoken: invalid input")

// Signer 使用 HS256 签发服务间 token。
type Signer struct {
	secret   []byte
	issuer   string
	audience string
	now      func() time.Time
}

// NewSigner 创建服务间凭据签发器。
func NewSigner(secret, issuer, audience string) *Signer {
	return &Signer{
		secret:   []byte(strings.TrimSpace(secret)),
		issuer:   strings.TrimSpace(issuer),
		audience: strings.TrimSpace(audience),
		now:      time.Now,
	}
}

// Sign 签发最小 claims 的服务 token。
func (s *Signer) Sign(subject string, ttl time.Duration, options ...Option) (string, error) {
	subject = strings.TrimSpace(subject)
	if len(s.secret) == 0 || subject == "" || ttl <= 0 {
		return "", ErrInvalidInput
	}
	claims := Claims{
		Issuer:   s.issuer,
		Subject:  subject,
		Audience: s.audience,
		Expires:  s.now().Add(ttl).Unix(),
		IssuedAt: s.now().Unix(),
		ID:       randomID(),
	}
	for _, option := range options {
		option(&claims)
	}
	header := map[string]string{"alg": "HS256", "typ": "JWT"}
	hb, _ := json.Marshal(header)
	pb, _ := json.Marshal(claims)
	unsigned := enc(hb) + "." + enc(pb)
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + enc(mac.Sum(nil)), nil
}

// Claims 是服务 token 的 JSON payload。
type Claims struct {
	Issuer      string   `json:"iss,omitempty"`
	Subject     string   `json:"sub"`
	Audience    string   `json:"aud,omitempty"`
	Expires     int64    `json:"exp"`
	IssuedAt    int64    `json:"iat"`
	ID          string   `json:"jti"`
	Roles       []string `json:"roles,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

// Option 调整服务 token claims。
type Option func(*Claims)

// WithRoles 写入角色。
func WithRoles(roles ...string) Option {
	return func(c *Claims) { c.Roles = append([]string(nil), roles...) }
}

// WithPermissions 写入权限。
func WithPermissions(perms ...string) Option {
	return func(c *Claims) { c.Permissions = append([]string(nil), perms...) }
}

func enc(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func randomID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return enc(b)
}
