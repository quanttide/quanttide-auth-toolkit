# quanttide-auth-toolkit 契约

## 角色

- authorization server（身份云 `qtcloud-auth`）：负责登录、注册、验证码、签发 access token。
- resource server：`qtcloud-pay`、`qtcloud-learn` 等接入方，负责保护本域 API。
- toolkit：双方之间的接入协议库，封装 resource server 侧重复实现。

## 最小配置面

| 环境变量 | 必填 | 说明 |
|----------|------|------|
| `SECRET_KEY` | 生产必填 | resource server 签发/校验服务间 HS256 token |
| `AUTH_JWT_PUBLIC_JWK` | 推荐 | authorization server 的 RSA public JWK 或 JWKS JSON |
| `AUTH_JWT_PUBLIC_PEM` | 兼容 | RSA public key PEM |
| `AUTH_JWKS_URL` | 推荐 | 远程 JWKS 地址，支持缓存和轮换。身份云尚未发布该端点，现在配了也没有可取的公钥 |
| `AUTH_JWT_ISSUER` | 可选 | 非空时强校验 `iss` |
| `AUTH_JWT_AUDIENCE` | 可选 | 非空时强校验 `aud` |

`ADMIN_TOKEN` 不在这张表里：它属于身份云的运维通道（`/admin/*` 走 FC 直连 + `X-Admin-Token`），本库不读这个变量。

生产至少应配置 `SECRET_KEY`，并配置一种 authorization server 公钥来源。若没有任何公钥来源，只能接受本域服务间凭据，不应打开匿名业务 API。

## 公钥获取

第一版支持三种来源：

1. 静态 JWK/JWKS：兼容 `qtcloud-pay` 当前 `AUTH_JWT_PUBLIC_JWK`。
2. 静态 PEM：兼容 `qtcloud-learn` 当前 `JWT_PUBLIC_KEY` 形态。
3. 远程 JWKS：面向后续 `/.well-known/jwks.json`，带缓存与按需刷新。

验证器必须只接受明确支持的算法。当前支持 `RS256` 与 `HS256`，拒绝 `none` 和未知算法。

## Claims 语义

toolkit 把不同来源 claims 标准化为：

- `Subject`：来自 `sub`，兼容 `user_id`、`customer_id`。
- `Issuer`：来自 `iss`。
- `Audience`：支持字符串或字符串数组。
- `Roles`：来自 `roles`。
- `Permissions`：来自 `permissions`。
- `ExpiresAt` / `IssuedAt` / `ID`：来自 `exp`、`iat`、`jti`。

`exp` 必须存在且未过期。`iss` / `aud` 只有在 resource server 配置期望值时才强校验，以兼容当前 `qtcloud-auth`。

## HTTP 失败语义

- 缺少 token：401。
- token 无效、过期、签名错误：401。
- token 有效但权限不足：403。
- 权限存储或 checker 异常：500，不能降级放行。
- 默认 fail-closed：受保护路由没有明确通过规则时拒绝。

userinfo 校验（`pkg/identity`）的对外错误响应体由包给出，使用方不再各写一份映射：

| 语义 | 状态码 | `code` |
|------|--------|--------|
| `ErrTokenRevoked` | 401 | `token_revoked` |
| `ErrTokenExpired` | 401 | `token_expired` |
| `ErrUnauthorized` | 401 | `authorization_required` |
| `ErrUpstream` 及其他未知错误 | 502 | `auth_upstream_unavailable` |

- `identity.WriteHTTPError(w, err)` 写出固定形状 `{"error":{"code":"...","message":"..."}}`。
- 要保留使用方自己的响应体形状时，用 `identity.HTTPError(err)` 取 `(status, code, message)` 自行渲染；对外的状态码与 `code` 仍以上表为准。
- 未知错误一律 502，不得降级为放行。
- 401 与 403 必须带 `WWW-Authenticate`（RFC 6750 §3）：没带凭据时只有 `Bearer`、不附错误信息；凭据无效/过期/撤销附 `error="invalid_token"`；已认证但权限不足附 `error="insufficient_scope"`（403）。`error_description` 只放 ASCII 文案，中文文案留在响应体的 `message` 里——头里放非 ASCII 会让严格的 OAuth 客户端解析失败。

## 权限与属主

toolkit 提供权限与属主的接口与纯逻辑：

- `rbac.PermissionChecker`：按主体和权限判断是否允许。
- `rbac.RolePermissions` 与 `rbac.NewMemoryChecker`：角色→权限表的内存实现，供角色集合小、变化少的服务直接用。
- `owner.MatchSubject`：判断 claims subject 与资源属主是否一致。
- resource server 仍持有自己的角色数据、权限矩阵的来源与维护，以及资源归属查询；toolkit 不读库，也不知道谁是管理员。

## 服务间凭据

resource server 可用 `SECRET_KEY` 签发 HS256 service token。service token 必须包含 `sub`、`exp`、`iat`、`jti`，可选 `roles` / `permissions`。签发方不得把密钥写入代码或日志。

## 客户端接入

静态站（lite 家族）与客户端（Flutter）是 authorization server 的直接调用方，只走公开端点，不持有任何 secret：

| 端点 | 方法 | 说明 |
|------|------|------|
| `/oauth/token` | POST | 表单 `grant_type=password` + `username`/`password`，响应 `access_token` |
| `/userinfo` | GET | Bearer 取账号信息：`sub`/`username`/`email`/`phone`/`nickname` |
| `/userinfo` | POST | 改昵称——用 POST 而非 PATCH：传统版 API 网关不支持 PATCH 方法（网关实测报错） |
| `/oauth/password/change` | POST | JSON `old_password`/`new_password` |
| `/tokens` | POST | JSON `name`/`expires_in_days`（0=不过期）：创建长期访问令牌，明文只返回一次 |
| `/tokens` | GET | 列出本人令牌（不含明文与哈希），已撤销的也在列 |
| `/tokens/{id}` | DELETE | 撤销本人令牌，即时生效、重复撤销也算成功 |
| `/oauth/register` | POST | JSON `username`/`password`（用户名 3—64 位、密码至少 6 位），响应 `access_token`：注册即进登录态 |

- token 存储：Web 为 localStorage（默认键 `quanttide-auth-jwt`），Flutter 为 SharedPreferences。
- 失败语义：
  - 服务端错误体字段不统一（OAuth 风格 `error`/`error_description`、网关或框架风格 `message`/`detail`），客户端按此顺序宽容取；都取不到才降级为 `HTTP <status>`。
  - 凭证错误返回 401，**不重试**。登录（`/oauth/token`）的 401 一律提示 `CREDENTIAL_HINT`「账号或密码错误」——provider 返回的是两百多字符的英文 OAuth 原文，不上界面，留在网络面板与日志；其他端点的失败文案依次取 `error_description`/`error`/`message`/`detail`，都无才降级为 `HTTP <status>`。
  - 网关 502/503/504 属共享 RDS Serverless 冷启动唤醒，客户端自动重试（统一为 3 次 × 3 秒）。
  - 唤醒提示是身份云的交互口径，由客户端包提供：重试中显 `RetryInfo.hint`（已含「第 n/N 次」），耗尽后显 `WAKING_HINT`——各站不再自写文案。
  - 注册失败（用户名被占用、用户名长度、密码长度、邮箱/手机号已注册）由客户端按注册口径本地化，站点不再各写映射表。
  - 未持有 token 时调账号接口（`/userinfo`、`/oauth/password/change`）直接抛 401「未登录」，不发请求——页面按 401 回登录态即可，无需先判断有无 token。
- 运维端点（`/admin/*`）不经过客户端，走 FC 直连 + `X-Admin-Token`。
- 实现位置：Go 为 `packages/go`，TypeScript 为 `packages/typescript`（npm 包 `quanttide-auth`），React 绑定为 `packages/react`（npm 包 `react-quanttide-auth`）。

## 版本与兼容

Go module 位于 `packages/go`，发布用人类 tag `go/vX.Y.Z`，CI 自动建模块别名 tag `packages/go/vX.Y.Z`（早期历史 tag `packages/go/v0.0.1` 保留不变）。当前处于 `v0.1.x`，允许小步演进：新代码先进预发布（`-alpha.N`），正式版只收口；破坏性变更须在 CHANGELOG 写明破坏点与迁移动作，并同步更新 docs、示例与接入方。
