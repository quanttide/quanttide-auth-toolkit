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
	"os"
	"strings"
	"sync"
	"time"
)

var (
	ErrNoKeys     = errors.New("jwks: no rsa public keys")
	ErrInvalidJWK = errors.New("jwks: invalid jwk")
)

// defaultMinRefreshInterval 是启用刷新/保活选项后，未显式配置时的最小刷新间隔。
const defaultMinRefreshInterval = 30 * time.Second

// Key 是验签使用的 RSA 公钥，KeyID 来自 JWK kid。
type Key struct {
	KeyID  string
	Public *rsa.PublicKey
}

// Provider 提供可用于 JWT 验签的公钥集合。
type Provider interface {
	Keys(ctx context.Context) ([]Key, error)
}

// KeyIDProvider 是 Provider 的可选扩展：按令牌里的 kid 取公钥。
// 实现该接口的 Provider（例如 CachedProvider）可在未知 kid 时触发一次刷新。
type KeyIDProvider interface {
	KeysForKid(ctx context.Context, kid string) ([]Key, error)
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

// CachedProviderOptions 配置远程 JWKS 缓存。
// 零值保持 NewCachedProvider 的原有行为：只按 TTL 刷新，拉取失败即返回错误。
type CachedProviderOptions struct {
	URL    string
	TTL    time.Duration
	Client *http.Client
	// RefreshOnUnknownKey 在按 kid 取公钥且缓存中没有该 kid 时，主动刷新一次。
	RefreshOnUnknownKey bool
	// StaleOnError 拉取失败时，若已有缓存则继续返回旧公钥集合。
	StaleOnError bool
	// MinRefreshInterval 两次未知 kid 强制刷新或失败重试之间的最小间隔；
	// 启用 RefreshOnUnknownKey 或 StaleOnError 且未配置时按 30 秒。
	MinRefreshInterval time.Duration
	// Now 注入时钟，测试用；nil 时用 time.Now。
	Now func() time.Time
}

type refreshCall struct {
	done chan struct{}
	keys []Key
	err  error
}

// CachedProvider 从远程 JWKS URL 拉取公钥并缓存。
type CachedProvider struct {
	url                 string
	ttl                 time.Duration
	client              *http.Client
	now                 func() time.Time
	refreshOnUnknownKey bool
	staleOnError        bool
	minRefreshInterval  time.Duration

	mu          sync.Mutex
	cached      []Key
	expiresAt   time.Time
	lastForced  time.Time
	lastFailure time.Time
	inFlight    *refreshCall
}

// NewCachedProvider 创建远程 JWKS Provider，保持只按 TTL 刷新的原有行为。
func NewCachedProvider(url string, ttl time.Duration, client *http.Client) *CachedProvider {
	return NewCachedProviderWithOptions(CachedProviderOptions{
		URL:    url,
		TTL:    ttl,
		Client: client,
	})
}

// NewCachedProviderWithOptions 按选项创建远程 JWKS Provider。
func NewCachedProviderWithOptions(opts CachedProviderOptions) *CachedProvider {
	if opts.Client == nil {
		opts.Client = http.DefaultClient
	}
	if opts.TTL <= 0 {
		opts.TTL = 5 * time.Minute
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.MinRefreshInterval <= 0 && (opts.RefreshOnUnknownKey || opts.StaleOnError) {
		opts.MinRefreshInterval = defaultMinRefreshInterval
	}
	return &CachedProvider{
		url:                 strings.TrimSpace(opts.URL),
		ttl:                 opts.TTL,
		client:              opts.Client,
		now:                 opts.Now,
		refreshOnUnknownKey: opts.RefreshOnUnknownKey,
		staleOnError:        opts.StaleOnError,
		minRefreshInterval:  opts.MinRefreshInterval,
	}
}

// Keys 返回缓存中的公钥，过期时重新拉取。
func (p *CachedProvider) Keys(ctx context.Context) ([]Key, error) {
	return p.keys(ctx, "", false)
}

// KeysForKid 按令牌的 kid 取公钥；启用 RefreshOnUnknownKey 时，未知 kid 会触发一次刷新。
func (p *CachedProvider) KeysForKid(ctx context.Context, kid string) ([]Key, error) {
	return p.keys(ctx, kid, p.refreshOnUnknownKey)
}

func (p *CachedProvider) keys(ctx context.Context, kid string, refreshOnMiss bool) ([]Key, error) {
	p.mu.Lock()
	now := p.now()
	hasCache := len(p.cached) > 0
	if hasCache {
		fresh := now.Before(p.expiresAt)
		if fresh {
			if !refreshOnMiss || kid == "" || hasKeyID(p.cached, kid) {
				out := cloneKeys(p.cached)
				p.mu.Unlock()
				return out, nil
			}
			if p.minRefreshInterval > 0 && !p.lastForced.IsZero() && now.Sub(p.lastForced) < p.minRefreshInterval {
				out := cloneKeys(p.cached)
				p.mu.Unlock()
				return out, nil
			}
		} else if p.staleOnError && p.minRefreshInterval > 0 && !p.lastFailure.IsZero() && now.Sub(p.lastFailure) < p.minRefreshInterval {
			out := cloneKeys(p.cached)
			p.mu.Unlock()
			return out, nil
		}
	}
	if call := p.inFlight; call != nil {
		p.mu.Unlock()
		select {
		case <-call.done:
			p.mu.Lock()
			if (call.err == nil || p.staleOnError) && len(p.cached) > 0 {
				out := cloneKeys(p.cached)
				p.mu.Unlock()
				return out, nil
			}
			err := call.err
			p.mu.Unlock()
			if err != nil {
				return nil, err
			}
			return nil, ErrNoKeys
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if p.url == "" {
		p.mu.Unlock()
		return nil, ErrNoKeys
	}
	forced := hasCache && now.Before(p.expiresAt) && refreshOnMiss && kid != "" && !hasKeyID(p.cached, kid)
	if forced {
		p.lastForced = now
	}
	call := &refreshCall{done: make(chan struct{})}
	p.inFlight = call
	p.mu.Unlock()

	keys, err := p.fetch(ctx)

	p.mu.Lock()
	if err == nil {
		p.cached = keys
		p.expiresAt = p.now().Add(p.ttl)
		p.lastFailure = time.Time{}
	} else {
		p.lastFailure = p.now()
	}
	call.keys = keys
	call.err = err
	p.inFlight = nil
	close(call.done)
	if err != nil {
		if p.staleOnError && len(p.cached) > 0 {
			out := cloneKeys(p.cached)
			p.mu.Unlock()
			return out, nil
		}
		p.mu.Unlock()
		return nil, err
	}
	out := cloneKeys(p.cached)
	p.mu.Unlock()
	return out, nil
}

func (p *CachedProvider) fetch(ctx context.Context) ([]Key, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck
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
	return keys, nil
}

func hasKeyID(keys []Key, kid string) bool {
	for _, key := range keys {
		if key.KeyID == kid || key.KeyID == "" {
			return true
		}
	}
	return false
}

func cloneKeys(keys []Key) []Key {
	return append([]Key(nil), keys...)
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

// ParseRSAPublicPEM 解析第一个 RSA 公钥 PEM，支持 PKIX 与 PKCS1。
func ParseRSAPublicPEM(raw string) (Key, error) {
	keys, err := ParseRSAPublicPEMs(raw)
	if err != nil {
		return Key{}, err
	}
	return keys[0], nil
}

// ParseRSAPublicPEMs 解析 PEM 文本中的全部 RSA 公钥，
// 支持 PKIX（PUBLIC KEY）与 PKCS1（RSA PUBLIC KEY），忽略其他类型的 PEM 块。
func ParseRSAPublicPEMs(raw string) ([]Key, error) {
	rest := []byte(strings.TrimSpace(raw))
	var keys []Key
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type != "PUBLIC KEY" && block.Type != "RSA PUBLIC KEY" {
			continue
		}
		if parsed, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
			pub, ok := parsed.(*rsa.PublicKey)
			if !ok {
				return nil, ErrInvalidJWK
			}
			keys = append(keys, Key{Public: pub})
			continue
		}
		pub, err := x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		keys = append(keys, Key{Public: pub})
	}
	if len(keys) == 0 {
		return nil, ErrInvalidJWK
	}
	return keys, nil
}

// ParseRSAPublicPEMBase64 解析 base64 编码的 PEM 公钥文本。
func ParseRSAPublicPEMBase64(encoded string) ([]Key, error) {
	decoded, ok := decodeBase64PEM(encoded)
	if !ok {
		return nil, ErrInvalidJWK
	}
	return ParseRSAPublicPEMs(decoded)
}

// ReadRSAPublicPEMFile 读取并解析文件中的 RSA 公钥 PEM（也接受 base64 编码内容）。
func ReadRSAPublicPEMFile(path string) ([]Key, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parsePEMContent(string(raw))
}

// LoadRSAPublicKeys 从统一来源加载 RSA 公钥：PEM 全文、base64(PEM) 或文件路径。
// 检测顺序：含 PEM 头 -> 按 PEM 解析；可 base64 解码出 PEM -> 按 base64 解析；否则按文件路径读取。
func LoadRSAPublicKeys(source string) ([]Key, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return nil, ErrInvalidJWK
	}
	if strings.Contains(source, "-----BEGIN") {
		return ParseRSAPublicPEMs(source)
	}
	if keys, err := ParseRSAPublicPEMBase64(source); err == nil {
		return keys, nil
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		return nil, err
	}
	return parsePEMContent(string(raw))
}

func parsePEMContent(raw string) ([]Key, error) {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "-----BEGIN") {
		return ParseRSAPublicPEMs(raw)
	}
	return ParseRSAPublicPEMBase64(raw)
}

func decodeBase64PEM(encoded string) (string, bool) {
	s := strings.TrimSpace(encoded)
	if s == "" {
		return "", false
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding} {
		decoded, err := enc.DecodeString(s)
		if err != nil {
			continue
		}
		text := string(decoded)
		if strings.Contains(text, "-----BEGIN") {
			return text, true
		}
	}
	return "", false
}
