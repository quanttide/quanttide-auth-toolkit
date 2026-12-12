// Package middleware 提供 HTTP 身份认证和权限检查中间件。
package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/identity"
	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/rbac"
	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/tokenverify"
)

type contextKey string

const identityKey contextKey = "quanttide-auth.identity"

// Verifier 是 tokenverify.Verifier 的最小接口。
type Verifier interface {
	Verify(ctx context.Context, raw string) (*tokenverify.Claims, error)
}

// Identity 是注入请求上下文的认证主体。
type Identity struct {
	Subject     string
	Roles       []string
	Permissions []string
	Claims      *tokenverify.Claims
}

// FromContext 读取请求上下文中的身份。
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(identityKey).(Identity)
	return id, ok
}

// RequireAuth 校验 token 并注入身份。
func RequireAuth(verifier Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := bearerToken(r)
			if token == "" || verifier == nil {
				writeError(w, http.StatusUnauthorized, "unauthorized", identity.ChallengeNoCredentials)
				return
			}
			claims, err := verifier.Verify(r.Context(), token)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "unauthorized", identity.ChallengeInvalidToken)
				return
			}
			id := Identity{
				Subject:     claims.Subject,
				Roles:       append([]string(nil), claims.Roles...),
				Permissions: append([]string(nil), claims.Permissions...),
				Claims:      claims,
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, id)))
		})
	}
}

// RequirePermission 在 RequireAuth 之后检查本域权限。
func RequirePermission(checker rbac.PermissionChecker, permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := FromContext(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthorized", identity.ChallengeNoCredentials)
				return
			}
			if rbac.HasAny(id.Permissions, permission) {
				next.ServeHTTP(w, r)
				return
			}
			if checker == nil {
				writeError(w, http.StatusForbidden, "forbidden", identity.ChallengeInsufficientScope)
				return
			}
			allowed, err := checker.HasPermission(r.Context(), id.Subject, permission)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "permission lookup failed", "")
				return
			}
			if !allowed {
				writeError(w, http.StatusForbidden, "forbidden", identity.ChallengeInsufficientScope)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// bearerToken 兼容 Bearer 与服务间 X-Service-Token。
func bearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[len("bearer "):])
	}
	return strings.TrimSpace(r.Header.Get("X-Service-Token"))
}

// writeError 写出一层的 {"error":"..."} 响应；challenge 非空时补上
// WWW-Authenticate（RFC 6750 §3：401/403 必须带）。
func writeError(w http.ResponseWriter, status int, message, challenge string) {
	if challenge != "" {
		w.Header().Set("WWW-Authenticate", challenge)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
