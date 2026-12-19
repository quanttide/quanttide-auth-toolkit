# Changelog

## [Unreleased]

## [0.1.3] - 2026-12-19

### 变更

- 最低 Go 版本由 `1.26.4` 降至 `1.18`：仅调整 `go.mod` 的 `go` 指令，API、行为和依赖均未变化。使用方 `go.mod` 的 `go` 指令只需不低于 `1.18`；仍使用 1.26.x 的仓不受影响。

### 破坏点

无。

### 迁移动作

无。需要覆盖离线或旧工具链环境时，将使用方 `go.mod` 的 `go` 指令降到其本机可用版本（不低于 `1.18`）即可，不需要修改代码。

## [0.1.2] - 2026-12-19

收口 `0.1.2-alpha.1`，包内容与之一致，无新增变更。`0.1.2` 线新增 `pkg/jwks` 未知 `kid` 刷新与 stale-on-error、多块/PKCS1/base64/文件公钥加载；`pkg/tokenverify` 可选启用刷新与保活；`pkg/identity` 可叠加 `ErrorMapper`。默认行为不变。

### 破坏点

无。

### 迁移动作

无。需要新能力时改用 `NewCachedProviderWithOptions` 或 `tokenverify.Config` 的新可选字段；需要自定义错误码时用 `ErrorMapper` 叠加规则。

## [0.1.2-alpha.1] - 2026-12-19

### 新增

- `pkg/jwks` 新增 `CachedProviderOptions` / `NewCachedProviderWithOptions`：可选启用未知 `kid` 触发刷新、最小刷新间隔与 singleflight、拉取失败时使用已有缓存（stale-on-error）；`NewCachedProvider` 默认行为不变。
- `pkg/jwks` 新增 `KeyIDProvider` 可选接口；`CachedProvider` 实现 `KeysForKid`，供 `pkg/tokenverify` 在未知 `kid` 时触发刷新。
- `pkg/jwks` 新增 `ParseRSAPublicPEMs`（多块 PEM、PKIX + PKCS1）、`ParseRSAPublicPEMBase64`、`ReadRSAPublicPEMFile`、`LoadRSAPublicKeys`（PEM / base64(PEM) / 文件路径统一入口）；`ParseRSAPublicPEM` 保持原签名并兼容 PKCS1。
- `pkg/tokenverify` 新增可选配置 `StaticPublicPEMFile`、`JWKSRefreshOnUnknownKey`、`JWKSStaleOnError`、`JWKSMinRefreshInterval`；`StaticPublicPEM` 也可接受多块 PEM、PKCS1 与 base64(PEM)。
- `pkg/identity` 新增 `ErrorRule` / `ErrorMapper` / `Is` / `HTTPErrorWith` / `WriteHTTPErrorWith`：在默认 `HTTPError` 映射上叠加自定义 `(status, code, message)` 规则，支持领域错误与 403 挑战头；默认四个 `Code*` 常量与 `WWW-Authenticate` 行为不变。

### 破坏点

无。以上均为新增函数、类型与可选配置，既有默认行为保持不变。

### 迁移动作

无。需要新能力时改用 `NewCachedProviderWithOptions` 或 `tokenverify.Config` 的新可选字段；需要自定义错误码时用 `ErrorMapper` 叠加规则。

## [0.1.1] - 2026-12-15

本版收口 `0.1.1-beta.1`，包内容与之一致，无新增变更。`0.1.1` 线新增 `identity.HTTPError` / `WriteHTTPError` / `AuthBaseURL` / `WWWAuthenticate` 与挑战常量，`WriteHTTPError` 与 `pkg/middleware` 的 401/403 响应补 `WWW-Authenticate`。`pkg/identity` 的失败映射、挑战头与基址派生自本版起按正式版维护。

### 破坏点

无。

### 迁移动作

- 自写了 `writeAuthError` 一类 switch 的服务，整段换成 `identity.WriteHTTPError(w, err)`；要保留自有响应体形状的用 `identity.HTTPError(err)`；
- 自己渲染响应体的服务，在 401/403 上补 `identity.WWWAuthenticate(err)`（403 用 `identity.ChallengeInsufficientScope`）；
- 各仓 `Config` 里的 `AuthBase()` 换成 `identity.AuthBaseURL(c.APIBaseURL)`。

## [0.1.1-beta.1] - 2026-12-15

收口 `0.1.1-alpha.2`，API 与行为一致，无新增变更。文档与包注释的术语统一为 auth 规范说法：接入方 / authorization server / resource server、access token / personal access token（PAT）、userinfo 校验与本地验签；requirements / specification / toolkit-contract 移入 `docs/dev-guide/`。

### 破坏点

无。

### 迁移动作

无。

## [0.1.1-alpha.2] - 2026-12-12

### 新增

- `identity.WWWAuthenticate(err)` 与四个挑战常量：401/403 补上 `WWW-Authenticate`（RFC 6750 §3），`WriteHTTPError` 自动带头；`pkg/middleware` 的 401/403 同步带上。头里的 `error_description` 只用 ASCII，中文文案留在响应体。
- `identity.AuthBaseURL(apiBaseURL)`：从接入方的 API 网关基址派生身份云基址（网关下的 `/qtcloud-auth`），收掉四个业务仓各自写过的 `TrimRight` + 拼接。入参为空返回空串，让回查按 `ErrUpstream` 报错，不发相对路径请求。

### 破坏点

无。新增函数与常量，已有符号未改。唯一的行为变化是 `WriteHTTPError` 与 `pkg/middleware` 的 401/403 响应多了 `WWW-Authenticate` 头（响应体不变），这对客户端是加量不加价，但按规范属于响应变化，记在此处。

### 迁移动作

- 自己渲染响应体的服务，在 401/403 上补 `identity.WWWAuthenticate(err)`（403 用 `identity.ChallengeInsufficientScope`），否则声明支持 Bearer 的客户端拿不到 challenge；
- 各仓 `Config` 里的 `AuthBase()` 换成 `identity.AuthBaseURL(c.APIBaseURL)`，行为一致（含空值与尾斜杠处理）。

## [0.1.1-alpha.1] - 2026-12-12

### 新增

- `pkg/identity` 补上对外失败映射：`HTTPError(err)` 把四类语义换算成 `(status, code, message)`，`WriteHTTPError(w, err)` 按固定形状 `{"error":{"code":...,"message":...}}` 写出。四个业务仓此前各自写过一遍，长出一层/两层、空格/下划线四种口径；自此使用方不再自写映射（`HTTPError` 留给要保留自有响应体形状的仓）。

### 破坏点

无。两个函数与四个 `Code*` 常量均为新增，已有符号未改；未升级的使用方行为不变。

### 迁移动作

- 自写了 `writeAuthError` 一类 switch 的服务，整段换成 `identity.WriteHTTPError(w, err)`；
- 对外响应体是一层 `{"error":"..."}` 或自有信封的服务，改用 `identity.HTTPError(err)` 取 `(status, code, message)` 自行渲染，对外码以上表为准（`token_revoked` / `token_expired` / `authorization_required` / `auth_upstream_unavailable`）；
- 响应体形状与对外码的约定已写入 `docs/dev-guide/toolkit-contract.md` 的「HTTP 失败语义」。

## [0.1.0] - 2026-12-09

首个正式版，包内容与 `0.1.0-alpha.2` 一致，无新增变更。`pkg/identity` 回查与六个基础包（jwks、tokenverify、middleware、rbac、owner、servicetoken）自本版起按正式版维护。

## [0.1.0-alpha.2] - 2026-12-08

- 新增 `pkg/identity`：回查身份云 `/userinfo` 的客户端（`Client` / `New` / `Bearer` / `User`）
  - 同时覆盖登录态 JWT 与长期令牌（`qtpat_`）；长期令牌无签名可验，回查是唯一路径
  - 失败语义四类，用 `errors.Is` 判断：`ErrUnauthorized`、`ErrTokenRevoked`、`ErrTokenExpired`、`ErrUpstream`；原始错误码用 `errors.As` 取 `*Error`
  - 不做缓存（撤销要即时生效）、不提供中间件（401/502 对外口径归使用方）、不替使用方裁剪身份字段
  - 无凭据不发请求；`sub` 为空判上游异常，不放行
- README 补「两条接入路线」：回查为默认，本地验签只覆盖 JWT

## [0.1.0-alpha.1] - 2026-12-08

首个 `go/v*` 人类 tag 版本。代码内容与 `packages/go/v0.0.1` 一致（API 无变化），差别在发布机制：

- 引入人类 tag 线：推 `go/vX.Y.Z` 后，`release-go` 工作流跑质量闸（build / vet / test）并自动创建 `packages/go/vX.Y.Z` 模块别名 tag；历史 `packages/go/v0.0.1` 保留不变。
- 许可与发布工作流对齐（`1c7d03f`）。

六包内容（jwks、tokenverify、middleware、rbac、owner、servicetoken）见 0.0.1 一节。

## [0.0.1] - 2026-09-13

- 初始化 `pkg/jwks`：静态 JWK/JWKS、RSA 公钥 PEM 解析与远程 JWKS 缓存。
- 初始化 `pkg/tokenverify`：RS256/HS256 JWT 验签、过期校验与 claims 标准化。
- 初始化 `pkg/middleware`：HTTP Bearer token 验签、身份注入与权限检查中间件。
- 初始化 `pkg/rbac`：角色/权限纯逻辑与内存权限检查器。
- 初始化 `pkg/owner`：属主匹配工具。
- 初始化 `pkg/servicetoken`：HS256 服务间凭据签发。
- 初始化文档与示例：`docs/user-guide/auth.md`、`docs/dev-guide/design.md`、`examples/http-server`。
