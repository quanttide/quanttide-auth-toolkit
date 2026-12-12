# Go 接入指南

你的服务现在自己解 token、自己维护管理员名单，每接一个新业务云就抄一遍。这个包把这部分收走：请求进来，一次回查身份云，拿到 `sub` 和 `role`，业务侧只做三件事——认人、判权、映错。

前提是一个能跑的 Go 服务，请求上带 `Authorization: Bearer <token>`。接完 `/me` 就能回出账号，代码在下一节。

## 最小接法：一个文件

放到任何位置编译即通（Go 版本门槛见下一节「装」），没有业务侧自造的符号：

```go
package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/identity"
)

func main() {
	// 身份云是 API 网关下的 /qtcloud-auth
	auth := identity.New(strings.TrimRight(os.Getenv("AUTH_API_BASE_URL"), "/") + "/qtcloud-auth")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
		user, err := auth.UserInfo(r.Context(), r.Header.Get("Authorization"))
		if err != nil {
			writeAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, user)
	})
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func writeAuthError(w http.ResponseWriter, err error) {
	code, message, status := "auth_upstream_unavailable", "身份云暂时不可用，请稍后重试", http.StatusBadGateway
	switch {
	case errors.Is(err, identity.ErrTokenRevoked):
		code, message, status = "token_revoked", "令牌已撤销，请重新创建", http.StatusUnauthorized
	case errors.Is(err, identity.ErrTokenExpired):
		code, message, status = "token_expired", "令牌已过期，请重新登录", http.StatusUnauthorized
	case errors.Is(err, identity.ErrUnauthorized):
		code, message, status = "authorization_required", "未登录或凭据无效", http.StatusUnauthorized
	}
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
```

跑起来后（令牌由身份云发：网页登录后拿到的 JWT，或 `qtpat_` 前缀的长期令牌，后者在身份云 `/tokens` 上创建——本机试手先建一个长期令牌最省事）：

```bash
AUTH_API_BASE_URL=https://api.quanttide.com go run .
curl -H "Authorization: Bearer qtpat_..." localhost:8080/me
```

`writeAuthError` 是默认模板，照着用即可；既有几个业务仓的写法与它不同（为了兼容已经发出去的客户端），差异列在附录 A，不影响新服务。

## 装

模块路径 `github.com/quanttide/quanttide-auth-toolkit/packages/go`，要求 `go 1.26.4`：业务仓 `go.mod` 的 `go` 指令也要不低于它，低于时不会自动升 toolchain，直接报 `requires go >= 1.26.4`。

新服务照抄这个版本：

```bash
go get github.com/quanttide/quanttide-auth-toolkit/packages/go@v0.1.0
```

`go.mod` 里落成（`require` 与 `go get` 的版本号都不带 `v` 前缀）：

```
require github.com/quanttide/quanttide-auth-toolkit/packages/go v0.1.0
```

`v0.1.0` 与先前几个业务仓用的 `v0.1.0-alpha.2` 包内容一致，差别只在发布机制（见 CHANGELOG）。各仓目前 pin 的版本见附录 A，只有需要和历史版本对齐时才去比。

## 两条路线怎么选

| 路线 | 什么时候用 |
|------|------------|
| 回查 `/userinfo`（`pkg/identity`） | 默认。JWT 与不透明长期令牌（`qtpat_`）通吃；长期令牌没有签名可验，只有这条路 |
| 本地验签（`pkg/tokenverify` + `pkg/jwks`） | 手里已有密钥或公钥、只接 JWT、愿意省掉一跳 |

判据只有一条：请求上可能带 `qtpat_` 开头的长期令牌，就必须回查。两条路线并列，不互相封装——不要在上层再造一个「统一 Verifier」。

下面先讲回查（四个业务仓在用），本地验签在路线二。

## 路线一：回查（五步）

### 第一步 从 API base 派生身份云 base

业务云的 API 网关基址放一个环境变量，身份云是它下面的 `/qtcloud-auth`。四个仓都叫 `<仓名大写>_API_BASE_URL`，新服务沿这个规律起名，本文示例统一用 `AUTH_API_BASE_URL`，默认值取 `https://api.quanttide.com`（四仓的具体变量名见附录 A）：

```go
// Config 业务服务的网关配置
type Config struct {
	APIBaseURL string // 例：https://api.quanttide.com
}

// AuthBase 身份云上游基址（qtcloud-auth，本服务唯一允许的上游依赖）
func (c *Config) AuthBase() string {
	return strings.TrimRight(c.APIBaseURL, "/") + "/qtcloud-auth"
}
```

`APIBaseURL` 从环境变量读进来（前面的最小示例为了少一层直接读了 `os.Getenv`，接进真实服务时收进结构体）。先 `TrimRight` 再拼，是因为有人会把变量写成带尾斜杠的形式，直接拼接会拼出 `//qtcloud-auth`。

### 第二步 建客户端

```go
auth := identity.New(cfg.AuthBase())
```

在路由组装阶段建一个，挂到各 handler 上复用（qtclass 在 `buildRouter` 里建，qtconsult 在 `Server.New` 里建，认领与实施反馈共用一个）。不要每个请求新建。

默认客户端超时 5 秒，`Client.HTTPClient` 可替换。要不要换成 15 秒，判据是这两条同时成立：服务在容器里冷启动，且首个请求要现做 TLS 握手到身份云——冷启动时这一步可能吃满 5 秒，表现为第一个请求 502 `auth_upstream_unavailable`（qtadmin 首次上线实测）。长连接常驻、或经内网低延迟链路访问的服务用默认值就够（qtclass、qtconsult、qtdata 都是默认值）。

```go
auth := identity.New(cfg.AuthBase())
auth.HTTPClient = &http.Client{Timeout: 15 * time.Second}
```

### 第三步 handler 里回查

与开头那份文件里的 `GET /me` 是同一段，配合五步读法单列一次：

```go
mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
	user, err := auth.UserInfo(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
})
```

`Authorization` 头原样交给 `UserInfo`，不在业务侧拆 token。包里发生的事：

- 用 `identity.Bearer` 取令牌：只认 `Bearer` 方案，大小写不敏感，取空直接 `ErrUnauthorized`，**不发请求**；
- 发 `GET <base>/userinfo`，头是 `Authorization: Bearer <token>`，响应体最多读 1 MB；
- 不做缓存：撤销要即时生效，所以每个受保护请求回查一次（暖机后毫秒级）；
- 200 且 `sub` 非空才算成功。`sub` 空按上游异常处理（`ErrUpstream`），不拿用户名当主键，也不放行；
- `ctx` 用 `r.Context()`，客户端断开时上游请求一起取消。

### 第四步 失败映射（业务侧写，包不写响应体）

包只给四类语义，用 `errors.Is` 判断：

| 语义 | 什么时候出现 |
|------|--------------|
| `identity.ErrUnauthorized` | 没有 `Authorization` 头、不是 Bearer、上游 401/403 且错误码不认识 |
| `identity.ErrTokenRevoked` | 上游 401 且 `{"error":"token_revoked"}` |
| `identity.ErrTokenExpired` | 上游 401 且 `{"error":"token_expired"}` |
| `identity.ErrUpstream` | 网络错误、超时、非 200/401/403 状态码、响应不是 JSON、`sub` 为空、`BaseURL` 没配 |

要身份云原始错误码与状态码，用 `errors.As` 取 `*identity.Error`（字段 `Kind`、`Code`、`Status`）。

映射直接抄开头的 `writeAuthError`。三条硬要求：

- 只按 `errors.Is` 分支，不比 `err.Error()` 字符串；
- 不按 HTTP 状态码 switch（`ErrUnauthorized`、`ErrTokenRevoked`、`ErrTokenExpired` 都是 401）；
- 上游故障不放行，默认分支一律 502，不要落成 401 之外的放行路径。

既有四个仓的写法（一层还两层响应体、码用空格还是下划线）见附录 A。

### 第五步 用哪些字段

`identity.User` 与 `/userinfo` 一一对应，包不替使用方裁剪：

| 字段 | 实际用法 | 注意 |
|------|----------|------|
| `Sub` | 落库主键与资源归属：qtclass 报名记录 `Subject`、qtconsult 认领人、qtdata 认领人 | 唯一可信的用户标识；为空时包直接报 `ErrUpstream` |
| `Username` / `Nickname` | 写进记录做展示、给前端当称呼 | 只作展示，不做判断 |
| `Role` | 只有一个值有语义：`admin`。qtclass 用它控制 `/admin/enrollments`，普通账号 403，服务里不维护管理员名单 | 不是组织内角色 |
| `Email` / `Phone` / `PhoneVerified` / `Picture` | 原样透传给前端 | — |
| `UpdatedAt` | 身份云当前实际回的是账号创建时间 | 按创建时间用，不要当「最近更新」展示 |

`/me` 这类接口直接把整个 `User` 写回响应（qtadmin、qtclass 都是 `writeJSON(w, http.StatusOK, user)`），要裁剪字段是业务侧的事。

属于个人而非企业的资源，用 `sub` 比一比就够了，qtdata 的认领判定就是这么写的：

```go
if claim.Owner != user.Sub {
	WriteError(w, "FORBIDDEN", "只能读自己认领的记录", http.StatusForbidden)
	return
}
```

这种单值归属没必要为它引入别的抽象；`pkg/owner` 的 `MatchSubject` 做的是同一件事（去空格后非空相等）。

## 路线二：本地验签（qtcloud-pay 的接法）

只在「手里已有密钥或公钥、且只接 JWT」时走这条路。qtcloud-pay 把验签与签发收在同一个 `internal/security` 里：

```go
verifier, err := tokenverify.New(tokenverify.Config{
	HMACSecret:      secretKey,
	StaticPublicJWK: authPublicJWK,
	StaticPublicPEM: authPublicPEM,
	Issuer:          issuer,
	Audience:        audience,
})

claims, err := verifier.Verify(ctx, raw)
if err != nil {
	if errors.Is(err, tokenverify.ErrExpiredToken) {
		return nil, ErrExpiredToken // 业务侧自己的错误
	}
	return nil, ErrInvalidToken
}
```

`tokenverify.Config` 字段：

| 字段 | 用途 |
|------|------|
| `HMACSecret` | HS256 共享密钥 |
| `StaticPublicJWK` / `StaticPublicPEM` | RS256 静态公钥，二选一 |
| `JWKSURL` / `JWKSCacheTTL` | 远程 JWKS 地址与缓存时长，`JWKSCacheTTL` 不填（`<= 0`）时按 5 分钟 |
| `Issuer` / `Audience` | 非空则校验 `iss` / `aud` |
| `Now` | 注入时钟，测试用 |

签发服务间令牌用 `servicetoken`：

```go
signer := servicetoken.NewSigner(secretKey, "qtcloud-pay", "qtcloud-pay")
token, err := signer.Sign(subject, time.Hour,
	servicetoken.WithRoles("service"),
	servicetoken.WithPermissions("payment:write"),
)
```

签出来的是 HS256 JWT，claims 为 `iss` / `sub` / `aud` / `exp` / `iat` / `jti`，`roles` 与 `permissions` 可选；输入为空（secret、subject、ttl）时 `Sign` 报 `ErrInvalidInput`。

`pkg/middleware` 是把这条路挂到 `net/http` 上的组合：

```go
handler := authmw.RequireAuth(verifier)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	id, _ := authmw.FromContext(r.Context())
	fmt.Fprintf(w, "hello %s\n", id.Subject)
}))
```

`RequireAuth` 认 `Authorization: Bearer <token>`，也认服务间用的 `X-Service-Token`，验过把 `Identity{Subject, Roles, Permissions, Claims}` 注入上下文；`RequirePermission(checker, permission)` 在它之后判权限，先看令牌里的 `permissions`，没有再问 `rbac.PermissionChecker`。

失败口径是现成的，不用读源码也能对：无令牌、或验签失败 → 401 `{"error":"unauthorized"}`；`FromContext` 取不到身份 → 401；令牌权限不够且 checker 判不通过（或 checker 为 `nil`）→ 403 `{"error":"forbidden"}`；checker 自己报错 → 500 `{"error":"permission lookup failed"}`。响应体都是一层 `{"error":"..."}`，跟前面默认模板的两层体不一样，接进来要跟自己的对外口径对齐（在外层包一层再改写即可）。这两个中间件目前没有业务仓在用。

## 单测：本地没有身份云就跑假服务

回查路线不用 mock 接口，`httptest` 起一个假身份云，把客户端指向它就行：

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

用这个假服务起自己的 handler，就能覆盖 `token_revoked`、`token_expired`、未知码三个分支。

本地验签路线不用起服务：`tokenverify.Config{HMACSecret: "secret"}` 造一个 token 直接验，需要固定时间时注入 `Now`。

## 排错

| 现象 | 原因 | 处理 |
|------|------|------|
| `go get` 报 `unknown revision` 或拉不到版本 | 代理缓存了建 tag 之前的 refs | `GOPROXY=direct` 拉，或等半小时；别当成 tag 打错 |
| `go` 报模块要求更高版本 | 本模块 `go 1.26.4`，而业务仓 `go` 指令更低时工具链不会自动升级 | 把业务仓 `go.mod` 的 `go` 指令提到 `1.26.4`（或加 `toolchain go1.26.4`） |
| 所有受保护请求 401 | `Authorization` 头没转发，或不是 Bearer 方案 | handler 里原样传 `r.Header.Get("Authorization")` |
| 401，但用户说刚登录 | 长期令牌被撤销或过期 | `errors.As` 取 `*identity.Error` 看 `Code`；这两类该提示重建令牌 |
| 502 集中在冷启动第一个请求 | 默认 5 秒超时不够首次 TLS 握手 | 注入 15 秒客户端（判据见第二步） |
| 持续 502 | 上游不可达、DNS、网关路径错 | 查 `AuthBase()` 派生结果与网络；不要改成放行 |
| 时有时无的 401 | 业务侧按状态码或字符串分支 | 改回 `errors.Is` |

## 附录 A 现有实现对照

已经接入的仓：

| 仓 | 用的包 | 干什么 | 网关环境变量 | pin 的版本 |
|----|--------|--------|--------------|------------|
| qtclass | `pkg/identity` | `/me` 回查账号；报名记录以 `sub` 落库；`role=admin` 判后台 | `QTCLASS_API_BASE_URL` | `v0.1.0-alpha.2` |
| qtadmin | `pkg/identity` | `/me` 回查账号；注入 15 秒超时客户端 | `QTADMIN_API_BASE_URL` | `v0.1.0-alpha.2` |
| qtconsult | `pkg/identity` | 认领与实施反馈共用一个客户端，`sub` 当认领人 | `QTCONSULT_API_BASE_URL` | `v0.1.0-alpha.2` |
| qtdata | `pkg/identity` | 配方认领以 `sub` 记录认领人 | `QTDATA_API_BASE_URL`（兼容 `API_BASE_URL`） | `v0.1.0` |
| qtcloud-pay | `pkg/tokenverify` + `pkg/servicetoken` | HS256 验签与服务间令牌签发 | — | `v0.0.1` |

四仓的网关基址默认值都是 `https://api.quanttide.com`。

`pkg/middleware`、`pkg/rbac`、`pkg/owner` 目前没有业务仓在用，只有 `examples/http-server` 演示。

错误映射的既有写法，改既有仓时才需要对：

| 语义 | qtclass | qtadmin | qtconsult / qtdata |
|------|---------|---------|--------------------|
| 已撤销 | `token_revoked`，401 | `token_revoked`，401 | 与过期合并成一句「登录已失效，请重新登录」，码 `unauthorized` / `UNAUTHORIZED` |
| 已过期 | `token_expired`，401 | `token_expired`，401 | 同上 |
| 其他无效凭据 | `authorization required`（空格），401 | `authorization_required`（下划线），401 | 同上 |
| 上游故障 | `auth upstream unavailable`，502 | `auth_upstream_unavailable`，502 | `identity_unavailable` / `IDENTITY_UNAVAILABLE`，502 |

响应体分两种：qtclass 是一层 `{"error":"..."}`，qtadmin、qtconsult、qtdata 是两层 `{"error":{"code":"...","message":"..."}}`。默认模板走的是 qtadmin 这一套（两层、下划线码、四支分开），只是文案换成中文。

## 附录 B 版本与升级

- 新版本发布用人类 tag `go/vX.Y.Z`；CI 跑 build / vet / test 后自动建 `packages/go/vX.Y.Z` 模块别名 tag；
- alpha/beta 阶段允许破坏性变更，升级前读 CHANGELOG 的失败语义段；
- 失败语义、端点、存储约定变更会在同一次提交内同步 `docs/toolkit-contract.md`，两者不一致时以契约文档为准。
