package tokenverify

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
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

func signRS256WithKid(t *testing.T, key *rsa.PrivateKey, kid string, payload map[string]any) string {
	t.Helper()
	headerBytes, err := json.Marshal(map[string]any{"alg": "RS256", "kid": kid, "typ": "JWT"})
	if err != nil {
		t.Fatal(err)
	}
	header := base64.RawURLEncoding.EncodeToString(headerBytes)
	pb, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	body := header + "." + base64.RawURLEncoding.EncodeToString(pb)
	sum := sha256.Sum256([]byte(body))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return body + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func jwksJSONFor(kid string, pub *rsa.PublicKey) string {
	return `{"keys":[{"kty":"RSA","kid":"` + kid + `","n":"` +
		base64.RawURLEncoding.EncodeToString(pub.N.Bytes()) + `","e":"` +
		base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()) + `"}]}`
}

func TestVerifyRS256PEMSources(t *testing.T) {
	key1, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	key2, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pkix, err := x509.MarshalPKIXPublicKey(&key1.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pkcs1 := x509.MarshalPKCS1PublicKey(&key2.PublicKey)
	bundle := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkix})) +
		string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: pkcs1}))
	path := filepath.Join(t.TempDir(), "keys.pem")
	if err := os.WriteFile(path, []byte(bundle), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	payload := map[string]any{"sub": "u-1", "exp": now.Add(time.Hour).Unix()}

	for name, cfg := range map[string]Config{
		"raw pem": {
			StaticPublicPEM: bundle,
			Now:             func() time.Time { return now },
		},
		"base64 pem": {
			StaticPublicPEM: base64.StdEncoding.EncodeToString([]byte(bundle)),
			Now:             func() time.Time { return now },
		},
		"pem file": {
			StaticPublicPEMFile: path,
			Now:                 func() time.Time { return now },
		},
	} {
		t.Run(name, func(t *testing.T) {
			v, err := New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := v.Verify(context.Background(), signRS256WithKid(t, key2, "ignored", payload)); err != nil {
				t.Fatalf("verify with second key: %v", err)
			}
		})
	}
}

func TestVerifyRS256JWKSRefreshOnUnknownKid(t *testing.T) {
	key1, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	key2, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	served := jwksJSONFor("k1", &key1.PublicKey)
	fetches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		fetches++
		_, _ = w.Write([]byte(served))
	}))
	defer srv.Close()

	now := time.Unix(1000, 0)
	v, err := New(Config{
		JWKSURL:                 srv.URL,
		JWKSCacheTTL:            time.Hour,
		JWKSRefreshOnUnknownKey: true,
		JWKSMinRefreshInterval:  time.Hour,
		Now:                     func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{"sub": "u-1", "exp": now.Add(time.Hour).Unix()}
	if _, err := v.Verify(context.Background(), signRS256WithKid(t, key1, "k1", payload)); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	served = jwksJSONFor("k2", &key2.PublicKey)
	mu.Unlock()
	if _, err := v.Verify(context.Background(), signRS256WithKid(t, key2, "k2", payload)); err != nil {
		t.Fatalf("unknown kid should refresh: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if fetches != 2 {
		t.Fatalf("fetches = %d, want 2", fetches)
	}
}

func TestVerifyRS256JWKSStaleOnError(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if fail {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(jwksJSONFor("k1", &key.PublicKey)))
	}))
	defer srv.Close()

	now := time.Unix(1000, 0)
	v, err := New(Config{
		JWKSURL:          srv.URL,
		JWKSCacheTTL:     time.Nanosecond,
		JWKSStaleOnError: true,
		Now:              func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	token := signRS256WithKid(t, key, "k1", map[string]any{"sub": "u-1", "exp": now.Add(time.Hour).Unix()})
	if _, err := v.Verify(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	mu.Lock()
	fail = true
	mu.Unlock()
	if _, err := v.Verify(context.Background(), token); err != nil {
		t.Fatalf("stale cache should still verify: %v", err)
	}
}
