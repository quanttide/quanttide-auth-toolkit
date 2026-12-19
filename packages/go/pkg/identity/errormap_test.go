package identity

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestErrorMapperCustomRules(t *testing.T) {
	errForbidden := errors.New("domain: forbidden")
	errTenant := errors.New("domain: tenant required")
	mapper := ErrorMapper{Rules: []ErrorRule{
		{Match: Is(errTenant), Status: http.StatusBadRequest, Code: "tenant_required", Message: "需要指定租户"},
		{Match: Is(errForbidden), Status: http.StatusForbidden, Code: "forbidden", Message: "无权访问"},
		{Match: Is(ErrTokenExpired), Status: http.StatusUnauthorized, Code: "token_expired", Message: "凭据已过期"},
	}}

	t.Run("custom tenant", func(t *testing.T) {
		status, code, message := mapper.Map(errTenant)
		if status != http.StatusBadRequest || code != "tenant_required" || message != "需要指定租户" {
			t.Fatalf("Map = %d %q %q", status, code, message)
		}
	})
	t.Run("custom forbidden", func(t *testing.T) {
		status, code, message := mapper.Map(errForbidden)
		if status != http.StatusForbidden || code != "forbidden" || message != "无权访问" {
			t.Fatalf("Map = %d %q %q", status, code, message)
		}
	})
	t.Run("override default error", func(t *testing.T) {
		status, code, _ := mapper.Map(ErrTokenExpired)
		if status != http.StatusUnauthorized || code != "token_expired" {
			t.Fatalf("Map = %d %q", status, code)
		}
	})
	t.Run("fallback to HTTPError", func(t *testing.T) {
		status, code, message := mapper.Map(ErrTokenRevoked)
		if status != http.StatusUnauthorized || code != CodeTokenRevoked || message == "" {
			t.Fatalf("Map = %d %q %q", status, code, message)
		}
	})
}

func TestWriteHTTPErrorWith(t *testing.T) {
	errForbidden := errors.New("domain: forbidden")
	mapper := ErrorMapper{Rules: []ErrorRule{{
		Match:   Is(errForbidden),
		Status:  http.StatusForbidden,
		Code:    "forbidden",
		Message: "无权访问",
	}}}
	rec := httptest.NewRecorder()
	WriteHTTPErrorWith(rec, errForbidden, mapper)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != ChallengeInsufficientScope {
		t.Fatalf("WWW-Authenticate = %q, want %q", got, ChallengeInsufficientScope)
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "forbidden" || body.Error.Message != "无权访问" {
		t.Fatalf("body = %s", rec.Body.String())
	}
}
