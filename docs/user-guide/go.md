# Go 接入指南

你的服务现在自己解 token、自己维护管理员名单，每接一个新服务就抄一遍。这个包把这部分收走：请求进来，一次 userinfo 校验，拿到 `sub` 和 `role`，业务侧只做三件事——身份校验、权限校验、错误映射。

前提是一个能跑的 Go 服务（Go 1.26.4 及以上），请求上带 `Authorization: Bearer <token>`。接完 `/me` 就能回出账号，代码在下一节。

## 最小接法：一个文件

放到任何位置编译即通，没有业务侧自造的符号：

```go
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/identity"
)

func main() {
	// 身份云是 API 网关下的 /qtcloud-auth，派生在包里
	auth := identity.New(identity.AuthBaseURL(os.Getenv("AUTH_API_BASE_URL")))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
		user, err := auth.UserInfo(r.Context(), r.Header.Get("Authorization"))
		if err != nil {
			identity.WriteHTTPError(w, err) // 四类语义 → 401 / 401 / 401 / 502，401 带 WWW-Authenticate
			return
		}
		writeJSON(w, http.StatusOK, user)
	})
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
```

`AUTH_API_BASE_URL` 指向 API 网关，不填时用 `https://api.quanttide.com`。令牌由身份云发：网页登录后拿到的 access token（JWT 格式），或 `qtpat_` 前缀的 personal access token（PAT）——PAT 在身份云 `/tokens` 上创建，本机试手先建一个最省事。

```bash
AUTH_API_BASE_URL=https://api.quanttide.com go run .
curl -H "Authorization: Bearer qtpat_..." localhost:8080/me
```

错误响应不用自己拼：`identity.WriteHTTPError(w, err)` 写出 `{"error":{"code":"token_revoked","message":"令牌已撤销，请重新创建"}}`，并给 401 补上 `WWW-Authenticate`。状态码、code、挑战头都由包里定，详见第四步。要保留自己的响应体形状（比如一层的 `{"error":"..."}`），改调 `identity.HTTPError(err)` 取 `(status, code, message)` 自己渲染——既有业务仓就是这么做的，写法见附录 A。

## 装

模块路径 `github.com/quanttide/quanttide-auth-toolkit/packages/go`，要求 `go 1.26.4`：业务仓 `go.mod` 的 `go` 指令也要不低于它，低于时不会自动升 toolchain，直接报 `requires go >= 1.26.4`。

新服务照抄这个版本：

```bash
go get github.com/quanttide/quanttide-auth-toolkit/packages/go@v0.1.1-alpha.2
```

`go.mod` 里落成（`require` 与 `go get` 的版本号都不带 `v` 前缀）：

```
require github.com/quanttide/quanttide-auth-toolkit/packages/go v0.1.1-alpha.2
```

要认清版本带上什么：

| 版本 | 有什么 |
|------|--------|
| `v0.1.1-alpha.1` 起 | `identity.HTTPError` / `WriteHTTPError`：四类语义的对外映射，不用自己写 switch |
| `v0.1.1-alpha.2` 起 | `identity.AuthBaseURL`：从网关基址派生身份云基址；`WriteHTTPError` 与中间件补 `WWW-Authenticate` |
| `v0.1.0` 及更早 | 只有四类错误语义（`Err*`），状态码、响应体、响应头全得自己定 |

当前在 alpha 线上，破坏性变更允许，但会在 CHANGELOG 里写明破坏点与迁移动作，升版前读那两节。现有各仓还都停在这之前，等于手上的包里没有上面这些函数，映射与基址派生仍各自写着。

## 校验令牌：userinfo 校验还是本地验签

「这个 token 是谁」的答案只有两个来源：

| 校验方式 | 答案从哪来 | 什么时候用 |
|------|-----------|------------|
| `GET /userinfo`（`pkg/identity`） | 把 token 发给身份云，问它 | 默认。access token 与 PAT（`qtpat_`，不透明串）通吃 |
| 本地验签（`pkg/tokenverify` + `pkg/jwks`） | 用密钥或公钥自己验签、自己读 | 手里已有密钥或公钥、只接 JWT、愿意少一次往返 |

判据一句话：请求上可能带 `qtpat_` 开头的 PAT，就必须走 userinfo 校验——那是不透明串，本地没有签可验；确认只接 access token，才够条件走本地验签。

两种校验方式并列，不互相封装——不要把两种校验合并成一个统一接口。下面先讲 userinfo 校验。

## userinfo 校验：把令牌发给身份云（五步）

### 第一步 从 API base 派生身份云 base

你的服务把 API 网关基址放一个环境变量，身份云是它下面的 `/qtcloud-auth`——这段派生在包里，不必再写：

```go
authBase := identity.AuthBaseURL(cfg.APIBaseURL) // 例：https://api.quanttide.com/qtcloud-auth
```

新服务的变量叫 `AUTH_API_BASE_URL`，沿用 `<服务名大写>_API_BASE_URL` 的规律，默认 `https://api.quanttide.com`；四仓各自的变量名列在附录 A。

`AuthBaseURL` 自己去两侧空白与尾斜杠（否则会拼出 `//qtcloud-auth`）；入参为空时返回空串，`UserInfo` 随后就按 `ErrUpstream` 报错，不会拿相对路径去发请求。

### 第二步 建客户端

```go
auth := identity.New(authBase)
```

在路由组装阶段建一个，挂到各 handler 上复用，不要每个请求新建。

默认客户端超时 5 秒，`Client.HTTPClient` 可替换。服务跑在容器里、冷启动后第一个请求要现做 TLS 握手到身份云时，5 秒可能不够，表现为第一个请求 502 `auth_upstream_unavailable`——这种服务一律换成 15 秒，暖机后请求仍是毫秒级：

```go
auth := identity.New(authBase)
auth.HTTPClient = &http.Client{Timeout: 15 * time.Second}
```

### 第三步 handler 里做 userinfo 校验

```go
mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
	user, err := auth.UserInfo(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		identity.WriteHTTPError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
})
```

`Authorization` 头原样交给 `UserInfo`，不在业务侧拆 token。

- 用 `identity.Bearer` 取令牌：只认 `Bearer` 方案，大小写不敏感，取空直接 `ErrUnauthorized`，**不发请求**；
- 发 `GET <base>/userinfo`，头是 `Authorization: Bearer <token>`，响应体最多读 1 MB；
- 不做缓存：撤销要即时生效，所以每个受保护请求都要做一次 userinfo 校验（暖机后毫秒级）；
- 200 且 `sub` 非空才算成功。`sub` 空按上游异常处理（`ErrUpstream`），不拿用户名当主键，也不放行；
- `ctx` 用 `r.Context()`，客户端断开时上游请求一起取消。

### 第四步 失败映射与挑战头（包里已定）

包把四类语义到 HTTP 的换算定死了，开头示例那行就是全部代码：

| 语义 | 什么时候出现 | 对外 |
|------|--------------|------|
| `identity.ErrUnauthorized` | 没有 `Authorization` 头、不是 Bearer、上游 401/403 且错误码不认识 | 401 `authorization_required` |
| `identity.ErrTokenRevoked` | 上游 401 且 `{"error":"token_revoked"}` | 401 `token_revoked` |
| `identity.ErrTokenExpired` | 上游 401 且 `{"error":"token_expired"}` | 401 `token_expired` |
| `identity.ErrUpstream` | 网络错误、超时、非 200/401/403 状态码、响应不是 JSON、`sub` 为空、`BaseURL` 没配 | 502 `auth_upstream_unavailable` |

传进来的既不是四类之一、也不能 `errors.Is` 到它们时，一律 502，不放行。

401 还会自动带上 `WWW-Authenticate`（RFC 6750 §3），否则声明支持 Bearer 的客户端拿不到 challenge：

| 情形 | 头 |
|------|----|
| 没带凭据（根本没向上游发请求） | `Bearer`，规范要求此时不附错误信息 |
| 凭据无效 / 过期 / 撤销 | `Bearer error="invalid_token", error_description="..."` |
| 已认证但权限不足（403） | `Bearer error="insufficient_scope", error_description="..."` |

头里的 `error_description` 只能是 ASCII（RFC 6749 的 `NQSCHAR`），所以那里是英文；中文文案在响应体的 `message` 里。

自己渲染响应体的用法：`identity.HTTPError(err)` 取 `(status, code, message)`，`identity.WWWAuthenticate(err)` 取同一个头值；403 用 `identity.ChallengeInsufficientScope`。

要身份云原始错误码与状态码，用 `errors.As` 取 `*identity.Error`（字段 `Kind`、`Code`、`Status`）。

既有四个仓的写法与包里这套不同（一层还两层响应体、码用空格还是下划线），差异见附录 A。

### 第五步 用哪些字段

`identity.User` 与 `/userinfo` 一一对应，包不替使用方裁剪：

| 字段 | 实际用法 | 注意 |
|------|----------|------|
| `Sub` | 落库主键与资源归属：谁创建了这条记录、这条记录归谁 | 唯一可信的用户标识；为空时包直接报 `ErrUpstream` |
| `Username` / `Nickname` | 写进记录做展示、给前端当称呼 | 只作展示，不做判断 |
| `Role` | 只有一个值有语义：`admin`。判后台就看它，普通账号给 403；服务里不维护管理员名单 | 不是组织内角色 |
| `Email` / `Phone` / `PhoneVerified` / `Picture` | 原样透传给前端 | — |
| `UpdatedAt` | 身份云当前实际回的是账号创建时间 | 按创建时间用，不要当「最近更新」展示 |

`/me` 这类接口直接把整个 `User` 写回响应就行，要裁剪字段是业务侧的事。

属于个人而非企业的资源，用 `owner.MatchSubject(subject, ownerID)` 判（去空格后非空相等），不要在业务侧再写一份比较。

## 本地验签：自己验 JWT

只在「手里已有密钥或公钥、且只接 JWT」时才用本地验签。验签用 `tokenverify`，材料从环境变量读进来，字段都是 `string`：

```go
var (
	// HS256 服务间令牌的共享密钥，与签发方是同一串；只验 RS256 时可留空
	hmacSecret = os.Getenv("SECRET_KEY")
	// RS256 身份云公钥，PEM 全文（含 BEGIN / END 两行）
	authPublicPEM = os.Getenv("AUTH_JWT_PUBLIC_PEM")
	// iss / aud：留空则不校验，填身份云对外根 URL 与本服务标识
	issuer   = os.Getenv("AUTH_JWT_ISSUER")  // 例：https://auth.cloud.quanttide.com
	audience = os.Getenv("AUTH_JWT_AUDIENCE") // 例：mpay
)

verifier, err := tokenverify.New(tokenverify.Config{
	HMACSecret:      hmacSecret,
	StaticPublicPEM: authPublicPEM,
	Issuer:          issuer,
	Audience:        audience,
})
if err != nil {
	return err // 公钥解析不了在这里就报，不必等到第一个请求
}

raw, err := identity.Bearer(r.Header.Get("Authorization")) // 剥 Bearer 前缀；Verify 自己也认裸 token
if err != nil {
	identity.WriteHTTPError(w, err) // 没带凭据 → 401 authorization_required
	return
}

claims, err := verifier.Verify(r.Context(), raw)
if err != nil {
	if errors.Is(err, tokenverify.ErrExpiredToken) {
		return nil, errTokenExpired // 业务侧自己定义的错误，过期提示重新登录
	}
	return nil, errInvalidToken
}
// claims.Subject 是用户标识；Roles / Permissions 是令牌自带的授权；Raw 是未标准化的原始 claims
```

`tokenverify.Config` 字段（全为 `string`，`Now` 除外）：

| 字段 | 填什么 |
|------|--------|
| `HMACSecret` | HS256 共享密钥。留空时 HS256 令牌一律 `ErrInvalidToken` |
| `StaticPublicJWK` | JWKS JSON 全文（`{"keys":[...]}`） |
| `StaticPublicPEM` | 单个 RSA 公钥的 PEM 全文 |
| `JWKSURL` | 远程 JWKS 地址；`JWKSCacheTTL`（`time.Duration`）不填或 `<= 0` 时按 5 分钟缓存 |
| `Issuer` / `Audience` | 非空才校验 `iss` / `aud` |
| `Now` | `func() time.Time`，注入时钟，测试用 |

RS256 令牌要能验，`StaticPublicJWK` / `StaticPublicPEM` / `JWKSURL` 三选一，都留空则该令牌一律 `ErrInvalidToken`。身份云当前没有发布 JWKS，走本地验签就得人工分发公钥 PEM——这也是 userinfo 校验作默认的原因之一。

签发服务间令牌用 `servicetoken`：

```go
signer := servicetoken.NewSigner(os.Getenv("SECRET_KEY"), "my-service", "mpay")
token, err := signer.Sign(subject, time.Hour,
	servicetoken.WithRoles("service"),
	servicetoken.WithPermissions("payment:write"),
)
```

签出来的是 HS256 JWT，claims 为 `iss` / `sub` / `aud` / `exp` / `iat` / `jti`，`roles` 与 `permissions` 可选；输入为空（secret、subject、ttl）时 `Sign` 报 `ErrInvalidInput`。

`pkg/middleware` 把本地验签挂到 `net/http` 上：

```go
handler := authmw.RequireAuth(verifier)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	id, _ := authmw.FromContext(r.Context())
	fmt.Fprintf(w, "hello %s\n", id.Subject)
}))
```

`RequireAuth` 认 `Authorization: Bearer <token>`，也认服务间用的 `X-Service-Token`，验过把 `Identity{Subject, Roles, Permissions, Claims}` 注入上下文；`RequirePermission(checker, permission)` 在它之后判权限，先看令牌里的 `permissions`，没有再问 `rbac.PermissionChecker`。

失败口径是现成的：无令牌、或验签失败 → 401 `{"error":"unauthorized"}`；`FromContext` 取不到身份 → 401；令牌权限不够且 checker 判不通过（或 checker 为 `nil`）→ 403 `{"error":"forbidden"}`；checker 自己报错 → 500 `{"error":"permission lookup failed"}`。401/403 同样带 `WWW-Authenticate`，与 userinfo 校验一致；响应体是一层 `{"error":"..."}`，与 `identity.WriteHTTPError` 的两层体不同——userinfo 校验与本地验签各有自己的对外口径，选一套即可，混用就在外层改写一次。

## 单测：本地没有身份云就跑假服务

userinfo 校验不用 mock 接口，`httptest` 起一个假身份云，把客户端指向它就行：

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

本地验签不用起服务：`tokenverify.Config{HMACSecret: "secret"}` 造一个 token 直接验，需要固定时间时注入 `Now`。

## 排错

| 现象 | 原因 | 处理 |
|------|------|------|
| `go get` 报 `unknown revision` 或拉不到版本 | 代理缓存了建 tag 之前的 refs | `GOPROXY=direct` 拉，或等半小时；别当成 tag 打错 |
| `go` 报模块要求更高版本 | 本模块 `go 1.26.4`，而业务仓 `go` 指令更低时工具链不会自动升级 | 把业务仓 `go.mod` 的 `go` 指令提到 `1.26.4`（或加 `toolchain go1.26.4`） |
| 所有受保护请求 401 | `Authorization` 头没转发，或不是 Bearer 方案 | handler 里原样传 `r.Header.Get("Authorization")` |
| 401，但用户说刚登录 | PAT 被撤销或过期 | `errors.As` 取 `*identity.Error` 看 `Code`；这两类该提示重建令牌 |
| 502 集中在冷启动第一个请求 | 默认 5 秒超时不够首次 TLS 握手 | 注入 15 秒客户端（判据见第二步） |
| 持续 502 | 上游不可达、DNS、网关路径错 | 查 `AuthBaseURL` 的派生结果与网络；不要改成放行 |
| 客户端报「拿不到认证挑战」 | 401/403 少了 `WWW-Authenticate` | 自己渲染响应体时同步调 `identity.WWWAuthenticate` |
| 时有时无的 401 | 业务侧按状态码或字符串分支 | 改回 `errors.Is` |

## 附录 A 现有实现对照

已经接入的仓：

| 仓 | 用的包 | 干什么 | 网关环境变量 |
|----|--------|--------|--------------|
| qtclass | `pkg/identity` | `/me` 做 userinfo 校验取账号；报名记录以 `sub` 落库；`role=admin` 判后台 | `QTCLASS_API_BASE_URL` |
| qtadmin | `pkg/identity` | `/me` 做 userinfo 校验取账号；注入 15 秒超时客户端 | `QTADMIN_API_BASE_URL` |
| qtconsult | `pkg/identity` | 认领与实施反馈共用一个客户端，`sub` 当认领人 | `QTCONSULT_API_BASE_URL` |
| qtdata | `pkg/identity` | 配方认领以 `sub` 记录认领人 | `QTDATA_API_BASE_URL`（兼容 `API_BASE_URL`） |
| qtcloud-pay | `pkg/tokenverify` + `pkg/servicetoken` | HS256 验签与服务间令牌签发 | — |

四仓的网关基址默认值都是 `https://api.quanttide.com`。各仓 pin 的版本一律以其 `go.mod` 为准，本页不记账。上表四行的版本都还在 `v0.1.1-alpha.2` 之前，也就是说它们手上的包里没有 `HTTPError` / `WriteHTTPError` / `AuthBaseURL`，映射与基址派生仍各自写着（差异见下面两张表）。除上表外，各仓与本页默认写法的具体差别：

- 客户端超时：四仓都用默认 5 秒；qtadmin 在首次上线时碰上冷启动第一个请求 502，之后改成注入 15 秒客户端。
- `/me` 写回：qtclass、qtadmin 直接 `writeJSON(w, http.StatusOK, user)`，不裁剪字段。
- 属主判定：qtdata 直接比 `sub`，没走 `owner.MatchSubject`：

  ```go
  if claim.Owner != user.Sub {
  	WriteError(w, "FORBIDDEN", "只能读自己认领的记录", http.StatusForbidden)
  	return
  }
  ```

- 验签：qtcloud-pay 把验签与服务间令牌签发收在同一个 `internal/security` 包里。
- 中间件：`pkg/middleware`、`pkg/rbac`、`pkg/owner` 目前没有业务仓在用，只有 `examples/http-server` 演示。

错误映射的既有写法，改既有仓时才需要对：

| 语义 | qtclass | qtadmin | qtconsult / qtdata |
|------|---------|---------|--------------------|
| 已撤销 | `token_revoked`，401 | `token_revoked`，401 | 与过期合并成一句「登录已失效，请重新登录」，码 `unauthorized` / `UNAUTHORIZED` |
| 已过期 | `token_expired`，401 | `token_expired`，401 | 同上 |
| 其他无效凭据 | `authorization required`（空格），401 | `authorization_required`（下划线），401 | 同上 |
| 上游故障 | `auth upstream unavailable`，502 | `auth_upstream_unavailable`，502 | `identity_unavailable` / `IDENTITY_UNAVAILABLE`，502 |

响应体分两种：qtclass 是一层 `{"error":"..."}`，qtadmin、qtconsult、qtdata 是两层 `{"error":{"code":"...","message":"..."}}`。`identity.WriteHTTPError` 就是两层这一套（下划线码，文案中文）；qtclass 要统一时改调 `identity.HTTPError` 自己渲染一层体，不必再写 switch。

## 附录 B 版本与升级

- 新版本发布用人类 tag `go/vX.Y.Z`；CI 跑 build / vet / test 后自动建 `packages/go/vX.Y.Z` 模块别名 tag；
- 预发布（`-alpha.N` / `-beta.N`）同样走这条线：人类 tag 与别名 tag 都推，`go get` 能直接拉到，不需要等正式版；
- 新代码一律先进预发布，正式版只收口（不装新代码）；
- alpha/beta 阶段允许破坏性变更，升级前读 CHANGELOG 的「破坏点」与「迁移动作」两节；
- 失败语义、端点、存储约定变更会在同一次提交内同步 `docs/dev-guide/toolkit-contract.md`，两者不一致时以契约文档为准。
