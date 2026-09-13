// Package jwks 提供 RSA 公钥的 JWK/JWKS/PEM 解析与远程 JWKS 缓存。
package jwks

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	ErrNoKeys     = errors.New("jwks: no rsa public keys")
	ErrInvalidJWK = errors.New("jwks: invalid jwk")
)

// Key 是验签使用的 RSA 公钥，KeyID 来自 JWK kid。
type Key struct {
	KeyID  string
	Public *rsa.PublicKey
}

// Provider 提供可用于 JWT 验签的公钥集合。
type Provider interface {
	Keys(ctx context.Context) ([]Key, error)
}

// StaticProvider 返回固定公钥集合。
type StaticProvider struct {
	keys []Key
}

// NewStaticProvider 创建固定公钥 Provider。
func NewStaticProvider(keys []Key) *StaticProvider {
	return &StaticProvider{keys: append([]Key(nil), keys...)}
}

// Keys 返回固定公钥集合。
func (p *StaticProvider) Keys(context.Context) ([]Key, error) {
	if len(p.keys) == 0 {
		return nil, ErrNoKeys
	}
	return append([]Key(nil), p.keys...), nil
}

// CachedProvider 从远程 JWKS URL 拉取公钥，并按 TTL 缓存。
type CachedProvider struct {
	url    string
	ttl    time.Duration
	client *http.Client
	now    func() time.Time

	mu        sync.Mutex
	cached    []Key
	expiresAt time.Time
}

// NewCachedProvider 创建远程 JWKS Provider。
func NewCachedProvider(url string, ttl time.Duration, client *http.Client) *CachedProvider {
	if client == nil {
		client = http.DefaultClient
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &CachedProvider{
		url:    strings.TrimSpace(url),
		ttl:    ttl,
		client: client,
		now:    time.Now,
	}
}

// Keys 返回缓存中的公钥，过期时重新拉取。
func (p *CachedProvider) Keys(ctx context.Context) ([]Key, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.cached) > 0 && p.now().Before(p.expiresAt) {
		return append([]Key(nil), p.cached...), nil
	}
	if p.url == "" {
		return nil, ErrNoKeys
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("jwks: fetch %s: status %d", p.url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	keys, err := ParseJWKSet(string(body))
	if err != nil {
		return nil, err
	}
	p.cached = keys
	p.expiresAt = p.now().Add(p.ttl)
	return append([]Key(nil), p.cached...), nil
}

// ParseJWKSet 解析单个 JWK 或 JWKS JSON。
func ParseJWKSet(raw string) ([]Key, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrNoKeys
	}
	type jwk struct {
		KeyID string `json:"kid"`
		Kty   string `json:"kty"`
		N     string `json:"n"`
		E     string `json:"e"`
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal([]byte(raw), &set); err != nil || len(set.Keys) == 0 {
		var one jwk
		if err2 := json.Unmarshal([]byte(raw), &one); err2 != nil {
			if err != nil {
				return nil, err
			}
			return nil, err2
		}
		if one.Kty == "" && one.N == "" && one.E == "" {
			if err != nil {
				return nil, err
			}
			return nil, ErrInvalidJWK
		}
		set.Keys = append(set.Keys, one)
	}
	keys := make([]Key, 0, len(set.Keys))
	for _, item := range set.Keys {
		if item.Kty != "RSA" {
			continue
		}
		n, err := base64.RawURLEncoding.DecodeString(item.N)
		if err != nil {
			return nil, err
		}
		eb, err := base64.RawURLEncoding.DecodeString(item.E)
		if err != nil {
			return nil, err
		}
		e := 0
		for _, b := range eb {
			e = e<<8 + int(b)
		}
		if e == 0 || len(n) == 0 {
			return nil, ErrInvalidJWK
		}
		keys = append(keys, Key{KeyID: item.KeyID, Public: &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: e}})
	}
	if len(keys) == 0 {
		return nil, ErrNoKeys
	}
	return keys, nil
}

// ParseRSAPublicPEM 解析 PKIX RSA 公钥 PEM。
func ParseRSAPublicPEM(raw string) (Key, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(raw)))
	if block == nil {
		return Key{}, ErrInvalidJWK
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return Key{}, err
	}
	key, ok := pub.(*rsa.PublicKey)
	if !ok {
		return Key{}, ErrInvalidJWK
	}
	return Key{Public: key}, nil
}
