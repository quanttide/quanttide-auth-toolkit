# Go 接入指南

`packages/go` 是各业务云 client provider 接入身份云时共用的 Go 包。模块路径 `github.com/quanttide/quanttide-auth-toolkit/packages/go`，模块自身要求 `go 1.26.4`。

已接入的仓与用法：

| 仓 | 用的包 | 干什么 |
|----|--------|--------|
| qtclass provider | `pkg/identity` | `/me` 回查账号；报名记录以 `sub` 落库；`role=admin` 判后台 |
| qtadmin provider | `pkg/identity` | `/me` 回查账号；注入 15 秒超时客户端 |
| qtconsult provider | `pkg/identity` | 认领与实施反馈共用一个客户端，`sub` 当认领人 |
| qtdata provider | `pkg/identity` | 配方认领以 `sub` 记录认领人 |
| qtcloud-pay provider | `pkg/tokenverify` + `pkg/servicetoken` | HS256 验签与服务间令牌签发 |

`pkg/middleware`、`pkg/rbac`、`pkg/owner` 目前没有业务仓在用，只有 `examples/http-server` 演示。

## 装

```bash
go get github.com/quanttide/quanttide-auth-toolkit/packages/go@v0.1.0
```

`go.mod` 里落成：

```
require github.com/quanttide/quanttide-auth-toolkit/packages/go v0.1.0
```

各使用方 pin 的版本不一致，升级时对齐自己想用的那个：qtclass、qtadmin、qtconsult 是 `v0.1.0-alpha.2`，qtdata 是 `v0.1.0`，qtcloud-pay 是 `v0.0.1`。`v0.1.0` 与 `alpha.2` 包内容一致，差别只在发布机制（见 CHANGELOG）。`require` 与 `go get` 的版本号都不带 `v` 前缀。

## 回查路线：五步

### 第一步 从 API base 派生身份云 base

业务云的 API 网关基址是一个环境变量，身份云是它下面的 `/qtcloud-auth`。四个仓都是同一个写法：

```go
// AuthBase 身份云上游基址（qtcloud-auth，本服务唯一允许的上游依赖）
func (c *Config) AuthBase() string {
	return strings.TrimRight(c.APIBaseURL, "/") + "/qtcloud-auth"
}
```

| 仓 | 环境变量 | 默认值 |
|----|----------|--------|
| qtclass | `QTCLASS_API_BASE_URL` | `https://api.quanttide.com` |
| qtadmin | `QTADMIN_API_BASE_URL` | `https://api.quanttide.com` |
| qtconsult | `QTCONSULT_API_BASE_URL` | `https://api.quanttide.com` |
| qtdata | `QTDATA_API_BASE_URL`（兼容 `API_BASE_URL`） | 同上 |

先 `TrimRight` 再去尾巴拼，是因为有人会把变量写成带尾斜杠的形式；直接字符串拼接会拼出 `//qtcloud-auth`。

### 第二步 建客户端

```go
auth := identity.New(cfg.AuthBase())
```

在路由组装阶段建一个，挂到各 handler 上复用（qtclass 在 `buildRouter` 里建，qtconsult 在 `Server.New` 里建，认领与实施反馈共用一个）。不要每个请求新建一个客户端。

qtadmin 多一行，把默认超时放宽：

```go
// toolkit 默认客户端超时 5 秒。容器冷启动时首次 TLS 握手到身份云就可能吃掉它，
// 表现为冷启动后第一个 /me 给 502 auth_upstream_unavailable（实测 2026-12-12 首次上线）。
// 放到 15 秒留余量；暖机后的请求仍在毫秒级。
auth := identity.New(cfg.AuthBase())
auth.HTTPClient = &http.Client{Timeout: 15 * time.Second}
```

`Client.HTTPClient` 可替换，`nil` 时用包里带 5 秒超时的默认客户端。跑在容器里、冷启动会拉长首次握手的服务，照 qtadmin 注入 15 秒；qtclass、qtconsult、qtdata 目前用默认值。

### 第三步 handler 里回查

```go
func (h *MeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, err := h.Auth.UserInfo(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}
```

四个仓的写法一致：`Authorization` 头原样交给 `UserInfo`，不在业务侧拆 token。包里发生的事：

- 用 `identity.Bearer` 取令牌：只认 `Bearer` 方案，大小写不敏感，取空直接 `ErrUnauthorized`，**不发请求**；
- 发 `GET <base>/userinfo`，头是 `Authorization: Bearer <token>`，响应体最多读 1 MB；
- 不做缓存：撤销要即时生效，所以每个受保护请求回查一次（暖机后毫秒级）；
- 200 且 `sub` 非空才算成功。`sub` 空按上游异常处理（`ErrUpstream`），不拿用户名当主键，也不放行；
- `ctx` 用 `r.Context()`，客户端断开时上游请求一起取消。

### 第四步 失败映射（业务侧写，包不写响应体）

包里只给四类语义，用 `errors.Is` 判断：

| 语义 | 什么时候出现 |
|------|--------------|
| `identity.ErrUnauthorized` | 没有 `Authorization` 头、不是 Bearer、上游 401/403 且错误码不认识 |
| `identity.ErrTokenRevoked` | 上游 401 且 `{"error":"token_revoked"}` |
| `identity.ErrTokenExpired` | 上游 401 且 `{"error":"token_expired"}` |
| `identity.ErrUpstream` | 网络错误、超时、非 200/401/403 状态码、响应不是 JSON、`sub` 为空、`BaseURL` 没配 |

要身份云原始错误码与状态码，用 `errors.As` 取 `*identity.Error`（字段 `Kind`、`Code`、`Status`）。

qtclass 的映射：

```go
func writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, identity.ErrTokenRevoked):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "token_revoked"})
	case errors.Is(err, identity.ErrTokenExpired):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "token_expired"})
	case errors.Is(err, identity.ErrUnauthorized):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authorization required"})
	default:
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "auth upstream unavailable"})
	}
}
```

qtadmin 的映射（同一套语义，`WriteError(w, code, message, status)` 带本地化文案）：

```go
case errors.Is(err, identity.ErrUnauthorized):
	WriteError(w, "authorization_required", "authorization required", http.StatusUnauthorized)
default:
	WriteError(w, "auth_upstream_unavailable", "auth upstream unavailable", http.StatusBadGateway)
```

qtconsult 与 qtdata 把前三类合并成一句「登录已失效，请重新登录」，上游故障单独一个码：

| 语义 | qtconsult | qtdata |
|------|-----------|--------|
| 前三种 | `unauthorized` + 中文文案 | `UNAUTHORIZED` + 中文文案 |
| 上游故障 | `identity_unavailable` | `IDENTITY_UNAVAILABLE` |

同一条语义现在有四种写法，`authorization required`（空格）与 `authorization_required`（下划线）并存；响应体也分两种：qtclass 是一层 `{"error":"..."}`，qtadmin、qtconsult、qtdata 是两层 `{"error":{"code":"...","message":"..."}}`，码的风格也不统一（下划线小写 vs 全大写）。接新服务时按调用方需要选一种，不要照抄半个。

三条硬要求：

- 只按 `errors.Is` 分支，不比 `err.Error()` 字符串；
- 不按 HTTP 状态码 switch（`ErrUnauthorized` 与 `ErrTokenRevoked` 都是 401）；
- 上游故障不放行，默认分支一律 502，不要落成 401 之外的放行路径。

### 第五步 用哪些字段

`identity.User` 与身份云 `/userinfo` 一一对应，包不替使用方裁剪：

| 字段 | 实际用法 | 注意 |
|------|----------|------|
| `Sub` | 落库主键与资源归属：qtclass 报名记录 `Subject`、qtconsult 认领人、qtdata 认领人 | 唯一可信的用户标识；为空时包直接报 `ErrUpstream` |
| `Username` / `Nickname` | 写进记录做展示、给前端当称呼 | 只作展示，不做判断 |
| `Role` | 只有一个值有语义：`admin`。qtclass 用它控制 `/admin/enrollments`，普通账号 403，服务里不维护管理员名单 | 不是组织内角色 |
| `Email` / `Phone` / `PhoneVerified` / `Picture` | 原样透传给前端 | — |
| `UpdatedAt` | 身份云当前实际回的是**账号创建时间**，不是最后更新时间 | 不要当「最近更新」展示 |

`/me` 这类接口直接把整个 `User` 写回响应（qtadmin、qtclass 都是 `writeJSON(w, http.StatusOK, user)`），要裁剪字段是业务侧的事。

属于个人而非企业的资源，用 `sub` 比一比就够了，qtdata 的认领判定就是这么写的：

```go
if claim.Owner != user.Sub {
	WriteError(w, "FORBIDDEN", "只能读自己认领的记录", http.StatusForbidden)
	return
}
```

这种单值归属没必要为它引入别的抽象；`pkg/owner` 的 `MatchSubject` 做的是同一件事（去空格后非空相等）。

## 本地验签路线（qtcloud-pay 的接法）

手里已有密钥或公钥、只想验 JWT，就走这条路，省一跳。qtcloud-pay 把验签与签发收在同一个 `internal/security` 里：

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

`RequireAuth` 认 `Authorization: Bearer <token>`，也认服务间用的 `X-Service-Token`，验过把 `Identity{Subject, Roles, Permissions, Claims}` 注入上下文；`RequirePermission(checker, permission)` 在它之后判权限，先看令牌里的 `permissions`，没有再问 `rbac.PermissionChecker`，checker 报错给 500，不通过给 403。这两个中间件目前没有业务仓在用，接入前先读源码确认失败口径是否与本服务一致。

## 单测怎么接

回查路线不需要 mock 接口，起一个假身份云就行（qtclass 报名测试、qtdata 认领测试都是这个接法）：

```go
auth := http.NewServeMux()
auth.HandleFunc("GET /userinfo", func(w http.ResponseWriter, r *http.Request) {
	if authStatus != http.StatusOK {
		w.WriteHeader(authStatus)
		_, _ = w.Write([]byte(authBody)) // 例：{"error":"token_revoked"}
		return
	}
	_, _ = w.Write([]byte(`{"sub":"sub-1","username":"zhangsan","nickname":"张三"}`))
})
up := httptest.NewServer(auth)
t.Cleanup(up.Close)

h := NewEnrollmentHandler(identity.New(up.URL), st, cohorts)
```

把 401 的响应体做成参数（qtclass 是 `newEnrollServerWithBody(t, 401, body)`），就能分别覆盖 `token_revoked`、`token_expired`、未知码三个分支。

本地验签路线不用起服务：`tokenverify.Config{HMACSecret: "secret"}` 造一个 token 直接验，需要固定时间时注入 `Now`。

## 排错

| 现象 | 原因 | 处理 |
|------|------|------|
| `go get` 报 `unknown revision` 或拉不到版本 | 代理缓存了建 tag 之前的 refs | `GOPROXY=direct` 拉，或等半小时；别当成 tag 打错 |
| `go` 报模块要求更高版本 | 本模块 `go 1.26.4` | 升业务仓 `go` 指令 |
| 所有受保护请求 401 | `Authorization` 头没转发，或不是 Bearer 方案 | handler 里原样传 `r.Header.Get("Authorization")` |
| 401，但用户说刚登录 | 长期令牌被撤销或过期 | `errors.As` 取 `*identity.Error` 看 `Code`；这两类该提示重建令牌 |
| 502 集中在冷启动第一个请求 | 默认 5 秒超时不够首次 TLS 握手 | 注入 15 秒客户端（qtadmin 的做法） |
| 持续 502 | 上游不可达、DNS、网关路径错 | 查 `AuthBase()` 派生结果与网络；不要改成放行 |
| 时有时无的 401 | 业务侧按状态码或字符串分支 | 改回 `errors.Is` |

## 版本与升级

- 新版本发布用人类 tag `go/vX.Y.Z`；CI 跑 build / vet / test 后自动建 `packages/go/vX.Y.Z` 模块别名 tag；
- alpha/beta 阶段允许破坏性变更，升级前读 CHANGELOG 的失败语义段；
- 失败语义、端点、存储约定变更会在同一次提交内同步 `docs/toolkit-contract.md`，两者不一致时以契约文档为准。
