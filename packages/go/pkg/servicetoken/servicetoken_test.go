package servicetoken

import (
	"context"
	"testing"
	"time"

	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/tokenverify"
)

func TestSigner(t *testing.T) {
	token, err := NewSigner("secret", "svc", "app").Sign("worker", time.Hour, WithRoles("operator"))
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := tokenverify.New(tokenverify.Config{HMACSecret: "secret", Issuer: "svc", Audience: "app"})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := verifier.Verify(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "worker" || len(claims.Roles) != 1 {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}
