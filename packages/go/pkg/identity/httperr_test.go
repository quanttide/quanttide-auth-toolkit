package identity

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPError(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{"revoked", ErrTokenRevoked, http.StatusUnauthorized, CodeTokenRevoked, "令牌已撤销，请重新创建"},
		{"expired", ErrTokenExpired, http.StatusUnauthorized, CodeTokenExpired, "令牌已过期，请重新登录"},
		{"unauthorized", ErrUnauthorized, http.StatusUnauthorized, CodeAuthorizationRequired, "未登录或凭据无效"},
		{"upstream", ErrUpstream, http.StatusBadGateway, CodeAuthUpstreamDown, "身份云暂时不可用，请稍后重试"},
		{"unknown", errors.New("boom"), http.StatusBadGateway, CodeAuthUpstreamDown, "身份云暂时不可用，请稍后重试"},
		{"wrapped by Error", &Error{Kind: ErrTokenRevoked, Code: CodeTokenRevoked, Status: 401}, http.StatusUnauthorized, CodeTokenRevoked, "令牌已撤销，请重新创建"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, code, message := HTTPError(tc.err)
			if status != tc.wantStatus || code != tc.wantCode || message != tc.wantMessage {
				t.Fatalf("HTTPError = %d %q %q, want %d %q %q",
					status, code, message, tc.wantStatus, tc.wantCode, tc.wantMessage)
			}
		})
	}
}

func TestWriteHTTPError(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteHTTPError(rec, fmt.Errorf("wrap: %w", ErrTokenExpired))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content-type = %q", ct)
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body 不是 JSON：%v（%s）", err, rec.Body.String())
	}
	if body.Error.Code != CodeTokenExpired || body.Error.Message == "" {
		t.Fatalf("body = %s", rec.Body.String())
	}
}
