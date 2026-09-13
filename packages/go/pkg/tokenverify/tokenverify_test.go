package tokenverify

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"testing"
	"time"
)

func TestVerifyRS256StaticJWK(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	v, err := New(Config{
		StaticPublicJWK: testJWK(&key.PublicKey),
		Issuer:          "qtcloud-auth",
		Audience:        "qtcloud-pay",
		Now:             func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	token := signRS256(t, key, map[string]any{
		"sub":         "user-1",
		"iss":         "qtcloud-auth",
		"aud":         []string{"qtcloud-pay"},
		"roles":       []string{"viewer"},
		"permissions": []string{"account:read"},
		"exp":         now.Add(time.Hour).Unix(),
	})
	claims, err := v.Verify(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "user-1" || claims.Issuer != "qtcloud-auth" || len(claims.Roles) != 1 {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestVerifyRequiresExpiryAndSubject(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	v, err := New(Config{StaticPublicJWK: testJWK(&key.PublicKey), Now: func() time.Time { return time.Unix(1000, 0) }})
	if err != nil {
		t.Fatal(err)
	}
	token := signRS256(t, key, map[string]any{"sub": "user-1"})
	if _, err := v.Verify(context.Background(), token); err == nil {
		t.Fatal("expected missing exp to fail")
	}
	expired := signRS256(t, key, map[string]any{"sub": "user-1", "exp": int64(999)})
	if _, err := v.Verify(context.Background(), expired); err != ErrExpiredToken {
		t.Fatalf("expired err = %v, want ErrExpiredToken", err)
	}
}

func TestVerifyServiceTokenHS256(t *testing.T) {
	now := time.Unix(1000, 0)
	v, err := New(Config{HMACSecret: "secret", Audience: "qtcloud-pay", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	token := signHS256Test(t, "secret", map[string]any{
		"sub": "svc",
		"aud": "qtcloud-pay",
		"exp": now.Add(time.Hour).Unix(),
	})
	claims, err := v.Verify(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "svc" {
		t.Fatalf("subject = %q", claims.Subject)
	}
}

func testJWK(pub *rsa.PublicKey) string {
	return `{"kty":"RSA","kid":"test-key","alg":"RS256","n":"` + base64.RawURLEncoding.EncodeToString(pub.N.Bytes()) + `","e":"` + base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()) + `"}`
}

func signRS256(t *testing.T, key *rsa.PrivateKey, payload map[string]any) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","kid":"test-key","typ":"JWT"}`))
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

func signHS256Test(t *testing.T, secret string, payload map[string]any) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	pb, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	unsigned := header + "." + base64.RawURLEncoding.EncodeToString(pb)
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signHS256(unsigned, []byte(secret)))
}
