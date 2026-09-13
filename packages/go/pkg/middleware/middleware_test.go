package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/rbac"
	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/servicetoken"
	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/tokenverify"
)

func TestRequireAuthAndPermission(t *testing.T) {
	signer := servicetoken.NewSigner("secret", "test", "app")
	token, err := signer.Sign("user-1", time.Hour, servicetoken.WithPermissions("account:read"))
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := tokenverify.New(tokenverify.Config{HMACSecret: "secret", Audience: "app"})
	if err != nil {
		t.Fatal(err)
	}
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := FromContext(r.Context())
		if !ok || id.Subject != "user-1" {
			t.Fatalf("missing identity: %+v", id)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	handler := RequireAuth(verifier)(RequirePermission(nil, "account:read")(okHandler))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rr.Code)
	}

	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want 401", rr.Code)
	}
}

func TestRequirePermissionUsesChecker(t *testing.T) {
	checker := rbac.NewMemoryChecker(
		rbac.RolePermissions{"user-1": {"viewer"}},
		rbac.RolePermissions{"viewer": {"account:read"}},
	)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := RequirePermission(checker, "account:read")(next)
	ctx := context.WithValue(context.Background(), identityKey, Identity{Subject: "user-1"})
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
}
