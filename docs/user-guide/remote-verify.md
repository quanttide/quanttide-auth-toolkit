# 远程校验：userinfo

概念与术语见[概念](../dev-guide/concepts.md)。本页只讲 Go 的远程校验接法。

默认的校验方式：把令牌发给身份云 `GET /userinfo`，问它「这个 token 是谁」。access token 与 PAT（`qtpat_`，不透明串）都走这一条；PAT 没有签名可验，只有这一条路。接口细节见 [API 参考](../api-references/go.md#pkgidentity)。

下面先给一个可编译的最小文件，再把五步拆开讲。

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

错误响应不用自己拼：`identity.WriteHTTPError(w, err)` 写出 `{"error":{"code":"token_revoked","message":"令牌已撤销，请重新创建"}}`，并给 401 补上 `WWW-Authenticate`。状态码、code、挑战头都由包里定，详见第四步。要保留自己的响应体形状（比如一层的 `{"error":"..."}`），改调 `identity.HTTPError(err)` 取 `(status, code, message)` 自己渲染。

上面就是全部接入代码。下面把这五步拆开。

## 第一步 从 API base 派生身份云 base

你的服务把 API 网关基址放一个环境变量，身份云是它下面的 `/qtcloud-auth`——这段派生在包里，不必再写：

```go
authBase := identity.AuthBaseURL(cfg.APIBaseURL) // 例：https://api.quanttide.com/qtcloud-auth
```

新服务的变量叫 `AUTH_API_BASE_URL`，沿用 `<服务名大写>_API_BASE_URL` 的规律，默认 `https://api.quanttide.com`。`AuthBaseURL` 对空白、尾斜杠与空值的处理见 [API 参考](../api-references/go.md#构造与校验)。

## 第二步 建客户端

```go
auth := identity.New(authBase)
```

在路由组装阶段建一个，挂到各 handler 上复用，不要每个请求新建。

默认客户端超时 5 秒，`Client.HTTPClient` 可替换。服务跑在容器里、冷启动后第一个请求要现做 TLS 握手到身份云时，5 秒可能不够，表现为第一个请求 502 `auth_upstream_unavailable`——这种服务一律换成 15 秒，暖机后请求仍是毫秒级：

```go
auth := identity.New(authBase)
auth.HTTPClient = &http.Client{Timeout: 15 * time.Second}
```

## 第三步 handler 里做远程校验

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
- 不做缓存：撤销要即时生效，所以每个受保护请求都要做一次远程校验（暖机后毫秒级）；
- 200 且 `sub` 非空才算成功。`sub` 空按上游异常处理（`ErrUpstream`），不拿用户名当主键，也不放行；
- `ctx` 用 `r.Context()`，客户端断开时上游请求一起取消。

## 第四步 失败映射与挑战头（包里已定）

包把四类语义到 HTTP 的换算定死了，开头示例那行 `identity.WriteHTTPError(w, err)` 就是全部代码：`ErrUnauthorized` / `ErrTokenRevoked` / `ErrTokenExpired` → 401，`ErrUpstream` 与未知错误 → 502，且不放行。响应体形如 `{"error":{"code":"token_revoked","message":"令牌已撤销，请重新创建"}}`。401 由包自动补 `WWW-Authenticate`（RFC 6750 §3），头里只放 ASCII 文案；403 用 `identity.ChallengeInsufficientScope`。

要自定义响应体时用 `identity.HTTPError(err)` 取 `(status, code, message)` 自己渲染，状态码、`code` 与挑战头仍以包为准；要身份云原始错误码与状态码，用 `errors.As` 取 `*identity.Error`。接入方还有自己的领域错误（如 403、租户缺失）时，用 `identity.ErrorMapper` 在默认映射上叠加规则，再交给 `identity.WriteHTTPErrorWith` 写出，挑战头仍由包统一生成。完整映射表、映射器与挑战值常量见 [API 参考的「对外错误输出」](../api-references/go.md#对外错误输出)与[自定义错误映射](../api-references/go.md#自定义错误映射)。

## 第五步 用哪些字段

`identity.User` 与 `/userinfo` 一一对应，包不替使用方裁剪。判断只看两个字段：

- `Sub`：唯一可信的用户标识，落库主键与资源归属都用它；为空时包直接报 `ErrUpstream`。
- `Role`：只有 `admin` 有语义，判后台就看它；服务里不维护管理员名单。

`Username` / `Nickname` / `Email` / `Phone` / `PhoneVerified` / `Picture` 只作展示与原样透传；`UpdatedAt` 当前实际是账号创建时间。完整字段表见 [API 参考的 `User`](../api-references/go.md#user)。

`/me` 这类接口直接把整个 `User` 写回响应就行，要裁剪字段是业务侧的事。

属于个人而非企业的资源，用 `owner.MatchSubject(subject, ownerID)` 判（去空格后非空相等），不要在业务侧再写一份比较。

