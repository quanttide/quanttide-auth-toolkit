# 单测：本地没有身份云就跑假服务

[远程校验](remote-verify.md)不用 mock 接口，`httptest` 起一个假身份云，把客户端指向它就行：

```go
func TestUserInfo(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		token    string
		wantSub  string
		wantKind error
	}{
		{name: "ok", status: 200, body: `{"sub":"sub-1","username":"zhangsan"}`, token: "Bearer qtpat_ok", wantSub: "sub-1"},
		{name: "revoked", status: 401, body: `{"error":"token_revoked"}`, token: "Bearer qtpat_revoked", wantKind: identity.ErrTokenRevoked},
		{name: "expired", status: 401, body: `{"error":"token_expired"}`, token: "Bearer qtpat_expired", wantKind: identity.ErrTokenExpired},
		{name: "no token", status: 200, body: `{}`, token: "", wantKind: identity.ErrUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(up.Close)

			user, err := identity.New(up.URL).UserInfo(context.Background(), tc.token)
			if tc.wantKind != nil {
				if !errors.Is(err, tc.wantKind) {
					t.Fatalf("err = %v, want %v", err, tc.wantKind)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if user.Sub != tc.wantSub {
				t.Fatalf("sub = %q, want %q", user.Sub, tc.wantSub)
			}
		})
	}
}
```

用这个假服务起自己的 handler，还能顺带断言 401 上的 `WWW-Authenticate`。

[本地验签](local-verify.md)不用起服务：`tokenverify.Config{HMACSecret: "secret"}` 造一个 token 直接验，需要固定时间时注入 `Now`。
