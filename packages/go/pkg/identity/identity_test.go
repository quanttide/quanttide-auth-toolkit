package identity

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL}
}

func TestUserInfoSuccess(t *testing.T) {
	var gotAuth string
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/userinfo" {
			t.Errorf("path = %s, want /userinfo", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"sub":"u-1","username":"alice","email":"a@example.com","phone":"","phone_verified":false,"nickname":"爱丽丝","picture":"https://example.com/a.png","role":"","updated_at":"2026-01-02T03:04:05Z"}`))
	})

	user, err := c.UserInfo(context.Background(), "bearer   abc.def.ghi ")
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if gotAuth != "Bearer abc.def.ghi" {
		t.Fatalf("上游收到的头 = %q，应规范化成 Bearer <token>", gotAuth)
	}
	if user.Sub != "u-1" || user.Username != "alice" || user.Nickname != "爱丽丝" {
		t.Fatalf("解析错: %+v", user)
	}
	if user.Email != "a@example.com" || user.Picture == "" {
		t.Fatalf("字段应全给，不替使用方裁剪: %+v", user)
	}
}

func TestUserInfoErrorCodes(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   error
		wantOk bool
	}{
		{http.StatusUnauthorized, `{"error":"invalid_token","error_description":"invalid or expired token"}`, ErrUnauthorized, true},
		{http.StatusUnauthorized, `{"error":"token_revoked","error_description":"令牌已撤销"}`, ErrTokenRevoked, true},
		{http.StatusUnauthorized, `{"error":"token_expired"}`, ErrTokenExpired, true},
		{http.StatusForbidden, `{"error":"invalid_token"}`, ErrUnauthorized, true},
		// 未知 401 语义按无效凭据处理，不冒充撤销/过期
		{http.StatusUnauthorized, `{"error":"some_new_code"}`, ErrUnauthorized, true},
		{http.StatusUnauthorized, `not json`, ErrUnauthorized, true},
	}
	for _, tc := range cases {
		t.Run(tc.body, func(t *testing.T) {
			c := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			_, err := c.UserInfo(context.Background(), "Bearer x")
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			// 三码互不串：撤销的绝不能判成过期或笼统无效
			for _, other := range []error{ErrUnauthorized, ErrTokenRevoked, ErrTokenExpired, ErrUpstream} {
				if other != tc.want && errors.Is(err, other) {
					t.Fatalf("err 同时命中 %v 与 %v", tc.want, other)
				}
			}
		})
	}
}

func TestUserInfoUpstreamFailures(t *testing.T) {
	t.Run("上游 500", func(t *testing.T) {
		c := newClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
		if _, err := c.UserInfo(context.Background(), "Bearer x"); !errors.Is(err, ErrUpstream) {
			t.Fatalf("err = %v, want ErrUpstream", err)
		}
	})

	t.Run("200 但 sub 为空", func(t *testing.T) {
		c := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"username":"alice"}`))
		})
		if _, err := c.UserInfo(context.Background(), "Bearer x"); !errors.Is(err, ErrUpstream) {
			t.Fatalf("sub 空应判上游异常，不是放行: %v", err)
		}
	})

	t.Run("200 但不是 JSON", func(t *testing.T) {
		c := newClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) })
		if _, err := c.UserInfo(context.Background(), "Bearer x"); !errors.Is(err, ErrUpstream) {
			t.Fatalf("err = %v, want ErrUpstream", err)
		}
	})

	t.Run("连不上", func(t *testing.T) {
		c := &Client{BaseURL: "http://127.0.0.1:1"}
		if _, err := c.UserInfo(context.Background(), "Bearer x"); !errors.Is(err, ErrUpstream) {
			t.Fatalf("err = %v, want ErrUpstream", err)
		}
	})

	t.Run("BaseURL 为空", func(t *testing.T) {
		c := &Client{}
		if _, err := c.UserInfo(context.Background(), "Bearer x"); !errors.Is(err, ErrUpstream) {
			t.Fatalf("err = %v, want ErrUpstream", err)
		}
	})
}

// 无凭据时不该发请求：直接判无效，少一次往返，也避免把空头打到上游。
func TestUserInfoWithoutBearer(t *testing.T) {
	called := false
	c := newClient(t, func(http.ResponseWriter, *http.Request) { called = true })
	for _, header := range []string{"", "Basic abc", "Bearer ", "bearer", "Token abc"} {
		if _, err := c.UserInfo(context.Background(), header); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("header %q: err = %v, want ErrUnauthorized", header, err)
		}
	}
	if called {
		t.Fatal("无凭据不该打上游")
	}
}

func TestBearer(t *testing.T) {
	cases := []struct {
		in    string
		token string
		ok    bool
	}{
		{"Bearer abc", "abc", true},
		{"bearer abc", "abc", true},
		{"BEARER abc", "abc", true},
		{"Bearer   abc  ", "abc", true},
		{"Bearer ", "", false},
		{"Bearer", "", false},
		{"Basic abc", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		token, ok := Bearer(tc.in)
		if token != tc.token || ok != tc.ok {
			t.Fatalf("Bearer(%q) = (%q,%v), want (%q,%v)", tc.in, token, ok, tc.token, tc.ok)
		}
	}
}

// Error 要能被 errors.As 取到原始错误码，日志与对外映射都要用。
func TestErrorCarriesCode(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"token_revoked"}`))
	})
	_, err := c.UserInfo(context.Background(), "Bearer x")
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("err 不是 *Error: %v", err)
	}
	if e.Code != "token_revoked" || e.Status != http.StatusUnauthorized {
		t.Fatalf("Error = %+v", e)
	}
}
