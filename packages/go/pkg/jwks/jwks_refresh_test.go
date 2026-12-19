package jwks

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func testJWKS(kid string, pub *rsa.PublicKey) string {
	return `{"keys":[{"kty":"RSA","kid":"` + kid + `","n":"` +
		base64.RawURLEncoding.EncodeToString(pub.N.Bytes()) + `","e":"` +
		base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()) + `"}]}`
}

func TestParseRSAPublicPEMsAndSources(t *testing.T) {
	key1 := testKey(t)
	key2 := testKey(t)
	pkix, err := x509.MarshalPKIXPublicKey(&key1.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pkcs1 := x509.MarshalPKCS1PublicKey(&key2.PublicKey)
	bundle := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkix})) +
		string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: pkcs1}))
	keys, err := ParseRSAPublicPEMs(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 {
		t.Fatalf("keys = %d, want 2", len(keys))
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(bundle))
	keys, err = ParseRSAPublicPEMBase64(encoded)
	if err != nil || len(keys) != 2 {
		t.Fatalf("base64 parse: keys=%d err=%v", len(keys), err)
	}
	path := filepath.Join(t.TempDir(), "public.pem")
	if err := os.WriteFile(path, []byte(bundle), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, source := range map[string]string{
		"pem":    bundle,
		"base64": encoded,
		"file":   path,
	} {
		keys, err = LoadRSAPublicKeys(source)
		if err != nil || len(keys) != 2 {
			t.Fatalf("LoadRSAPublicKeys(%s): keys=%d err=%v", name, len(keys), err)
		}
	}
	keys, err = ReadRSAPublicPEMFile(path)
	if err != nil || len(keys) != 2 {
		t.Fatalf("ReadRSAPublicPEMFile: keys=%d err=%v", len(keys), err)
	}
}

func TestCachedProviderRefreshOnUnknownKid(t *testing.T) {
	key1 := testKey(t)
	key2 := testKey(t)
	var mu sync.Mutex
	served := testJWKS("k1", &key1.PublicKey)
	fetches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		fetches++
		_, _ = w.Write([]byte(served))
	}))
	defer srv.Close()

	p := NewCachedProviderWithOptions(CachedProviderOptions{
		URL:                 srv.URL,
		TTL:                 time.Hour,
		RefreshOnUnknownKey: true,
		MinRefreshInterval:  time.Hour,
	})
	ctx := context.Background()
	if keys, err := p.KeysForKid(ctx, "k1"); err != nil || len(keys) != 1 {
		t.Fatalf("initial KeysForKid: keys=%d err=%v", len(keys), err)
	}
	mu.Lock()
	served = testJWKS("k2", &key2.PublicKey)
	mu.Unlock()

	keys, err := p.KeysForKid(ctx, "k2")
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0].KeyID != "k2" {
		t.Fatalf("keys after refresh = %+v", keys)
	}
	mu.Lock()
	if fetches != 2 {
		t.Errorf("fetches = %d, want 2", fetches)
	}
	mu.Unlock()

	// 最小刷新间隔内，再次出现未知 kid 不重复打上游。
	if _, err := p.KeysForKid(ctx, "k3"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if fetches != 2 {
		t.Fatalf("fetches = %d, want 2 (rate limited)", fetches)
	}
}

func TestCachedProviderStaleOnError(t *testing.T) {
	key1 := testKey(t)
	key2 := testKey(t)
	var mu sync.Mutex
	current := time.Unix(1000, 0)
	served := testJWKS("k1", &key1.PublicKey)
	fail := false
	fetches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		fetches++
		if fail {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(served))
	}))
	defer srv.Close()

	p := NewCachedProviderWithOptions(CachedProviderOptions{
		URL:                srv.URL,
		TTL:                time.Minute,
		StaleOnError:       true,
		MinRefreshInterval: time.Minute,
		Now:                func() time.Time { return current },
	})
	ctx := context.Background()
	if _, err := p.Keys(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	fail = true
	mu.Unlock()
	current = current.Add(2 * time.Minute)

	keys, err := p.Keys(ctx)
	if err != nil {
		t.Fatalf("stale fallback failed: %v", err)
	}
	if len(keys) != 1 || keys[0].KeyID != "k1" {
		t.Fatalf("stale keys = %+v", keys)
	}
	// 失败后的最小间隔内不重复打上游。
	if _, err := p.Keys(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if fetches != 2 {
		t.Fatalf("fetches = %d, want 2 (failure backoff)", fetches)
	}
	fail = false
	served = testJWKS("k2", &key2.PublicKey)
	mu.Unlock()

	current = current.Add(2 * time.Minute)
	keys, err = p.Keys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0].KeyID != "k2" {
		t.Fatalf("recovered keys = %+v", keys)
	}
}

func TestCachedProviderDefaultBehaviorUnchanged(t *testing.T) {
	key1 := testKey(t)
	var mu sync.Mutex
	current := time.Unix(1000, 0)
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if fail {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(testJWKS("k1", &key1.PublicKey)))
	}))
	defer srv.Close()

	p := NewCachedProviderWithOptions(CachedProviderOptions{
		URL: srv.URL,
		TTL: time.Minute,
		Now: func() time.Time { return current },
	})
	ctx := context.Background()
	if _, err := p.Keys(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	fail = true
	mu.Unlock()
	current = current.Add(2 * time.Minute)
	if _, err := p.Keys(ctx); err == nil {
		t.Fatal("默认行为应在上游失败时返回错误，不使用旧缓存")
	}
}

func TestCachedProviderSingleFlight(t *testing.T) {
	key1 := testKey(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	fetches := 0
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		fetches++
		mu.Unlock()
		once.Do(func() { close(started) })
		<-release
		_, _ = w.Write([]byte(testJWKS("k1", &key1.PublicKey)))
	}))
	defer srv.Close()

	p := NewCachedProvider(srv.URL, time.Minute, srv.Client())
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			_, err := p.Keys(context.Background())
			errs <- err
		}()
	}
	<-started
	time.Sleep(10 * time.Millisecond)
	close(release)
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if fetches != 1 {
		t.Fatalf("fetches = %d, want 1", fetches)
	}
}

func TestParseJWKSetErrors(t *testing.T) {
	if _, err := ParseRSAPublicPEMs("not pem"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := ParseRSAPublicPEMs(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("x")}))); err == nil {
		t.Fatal("expected error for unsupported pem")
	}
}
