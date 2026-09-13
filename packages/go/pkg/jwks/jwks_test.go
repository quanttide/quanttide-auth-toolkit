package jwks

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"testing"
)

func TestParseJWKSetSingleAndPEM(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"kty":"RSA","kid":"k1","n":"` + base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes()) + `","e":"` + base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes()) + `"}`
	keys, err := ParseJWKSet(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0].KeyID != "k1" || keys[0].Public.E != key.PublicKey.E {
		t.Fatalf("unexpected keys: %+v", keys)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseRSAPublicPEM(string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Public.E != key.PublicKey.E {
		t.Fatal("pem key mismatch")
	}
}
