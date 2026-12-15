# Changelog

## [0.1.2] - 2026-12-15

### Fixed
- 修正登录凭证错误的处理逻辑：现在可识别返回 400 `invalid_grant` 的响应（RFC 6749 §5.2），同时继续兼容旧版返回的 401；当账号或密码错误时，因此能正确报错。

## [Unreleased]

- 登录凭证错误兼容 400 `invalid_grant`（RFC 6749 §5.2，旧版服务端 401 仍兼容）：统一提示「账号或密码错误」，不重试。

## [0.1.1] - 2026-12-14

- 默认身份云地址不再读 `VITE_` 前缀变量（仓库约定禁止该前缀）：改读 `QTCLOUD_AUTH_BASE_URL`；未注入时按模式取——开发模式 `http://localhost:8080`，正式构建 `https://api.quanttide.com/qtcloud-auth`。页面要指别的地址，直接给 `AuthClient` 传 `baseUrl`。
- 本版收口 `0.1.1-alpha.1`，内容一致；版本线接在 `0.1.0` 之后（`0.1.0-alpha.8`、`0.1.0-beta.2` 两个号低于已发布的 `0.1.0`，npm 上装不到，不再续用）。

## [0.1.1-alpha.1] - 2026-12-14

- 默认身份云地址不再读 `VITE_` 前缀变量（仓库约定禁止该前缀）：改读 `QTCLOUD_AUTH_BASE_URL`；未注入时按模式取——开发模式 `http://localhost:8080`，正式构建 `https://api.quanttide.com/qtcloud-auth`。页面要指别的地址，直接给 `AuthClient` 传 `baseUrl`。
- 版本线接在 `0.1.0` 之后：`0.1.0-alpha.8`、`0.1.0-beta.2` 的号低于已发布的 `0.1.0`，npm 上装不到，不再续用。

## [0.1.0-beta.2] - 2026-12-13

- 覆盖 `0.1.0-beta.1`：那一版误发（不按预发布递进规则，从 `alpha.7` 直接跳 `beta.1`），本版按 `beta` 序列重发，内容与 `0.1.0-alpha.8` 一致——`UserInfo` 补 `email_verified` / `is_active` / `updated_at`，新增 `sendEmailCode()` / `verifyEmail(code)`，`DISABLED_HINT` 本地化停用提示。

## [0.1.0-alpha.8] - 2026-12-13

- `UserInfo` 补 `email_verified`、`is_active`、`updated_at`；解析缺 `is_active` 时按启用处理。
- 新增 `sendEmailCode()` 与 `verifyEmail(code)`：对应 `POST /oauth/email/send` 与 `POST /oauth/email/verify`，只走登录态，收件地址由服务端取。
- 新增 `DISABLED_HINT`：`account_disabled` 与中文原句都翻成「账号已停用，请联系管理员」；验证码无效/过期、邮箱已验证同样本地化。

## [0.1.0] - 2026-12-09

首个正式版，包内容与 `0.1.0-alpha.7` 一致，无新增变更。`AuthClient` 的登录、注册、唤醒重试、token 存储、账号信息与长期访问令牌（PAT）接口自本版起按正式版维护。

## [0.1.0-alpha.7] - 2026-12-08

长期访问令牌收进包，供账号中心的令牌页与后续连接器共用：

- 新增 `AuthClient.createToken({name, expiresInDays})`：`POST /tokens`，返回明文（只这一次）+ 前缀 + 有效期
- 新增 `AuthClient.listTokens()`：`GET /tokens`，下划线字段映射成驼峰，已撤销的也在列表里
- 新增 `AuthClient.revokeToken(id)`：`DELETE /tokens/{id}`，即时生效、重复撤销也算成功
- 新增类型 `PersonalToken` / `CreatedPersonalToken` / `CreateTokenOptions`；测试 32/32

## [0.1.0-alpha.6] - 2026-12-08

注册收进包，供各平台上线首屏用：原先量潮课堂 lite 站点内自写一份（直连 `/oauth/register` + 5 条报错映射表）。

- 新增 `AuthClient.register(username, password)`：`POST /oauth/register` JSON，成功即写本地 token（注册即进登录态）并返回 token
- 注册失败文案本地化：用户名被占用、用户名 3—64 位、密码至少 6 位、邮箱已注册、手机号已注册，五条服务端英文描述翻成中文口径；未知错误保留服务端文案
- 契约「客户端接入」补 `/oauth/register` 与注册失败口径；测试 24/24

## [0.1.0-alpha.5] - 2026-12-08

### 变更

- token 本地存储键改为 `quanttide-auth-jwt`（原 `qtcloud_account_jwt`）：键名随包名口径，一包一键，不再按站点各起一名（量潮课堂 lite 曾自起 `qtclass_account_jwt`，导致同一包写法不能互用）。升级后用户会掉一次登录态（旧键内容仍留在浏览器里，可手动清）

## [0.1.0-alpha.4] - 2026-12-08

生产实测：凭证错误时 provider 返回的是两百多字符的英文 OAuth 原文，两个使用方会原样显示给用户。

- 登录 401 统一提示中文口径「账号或密码错误」，不再回显服务端 `error_description`；英文原文留在网络面板与日志。导出 `CREDENTIAL_HINT` 供使用方复用
- 仅作用于 `/oauth/token`；其他端点（改昵称/改密码）仍取服务端文案
- 测试 19/19（改造 401 用例为英文原文输入，新增非 401 业务失败仍取服务端文案的用例）

## [0.1.0-alpha.3] - 2026-12-08

唤醒提示是身份云自身的交互口径，不是各站文案——收进包，两个使用方删掉本地复制。

- `RetryInfo` 增加 `hint`：由包生成的成品文案（含「第 n/N 次重试」），页面只写 `onRetry: (info) => setHint(info.hint)`；`attempt` 语义为「即将进行的第几次」，不再让页面自己拼句子
- 导出 `WAKING_HINT`：重试耗尽后的终态提示，各站共用同一句
- 发布工作流加 tarball 可用性自检：轮询官方 CDN 到 200 才算发布完成，不再靠人肉验证「别人装得上」

## [0.1.0-alpha.2] - 2026-12-08

第二个使用方（qtdata lite）接入时暴露的三个问题，均为包内缺陷而非使用方各自该重写的胶水：

- 失败信息被吞成 `HTTP 401`：服务端错误体字段不统一，`errorMessage` 原先只认 `error_description`/`error`；改为依次读 `error_description`/`error`/`message`/`detail`，都无才降级。
- 唤醒重试无进度：`login` 新增 `onRetry` 回调（回报 `attempt`/`retries`/`delayMs`），页面可显示「正在唤醒，第 n/N 次」，不必自己写重试循环。
- 未登录错误无状态码：无 token 调账号接口原抛 `AuthError('未登录')`（status 缺省），改为带 `401`，页面判 401 回登录态即可，无需先 `hasToken()`。
- 文档：`docs/dev-guide/toolkit-contract.md`「客户端接入」失败语义扩写；README 补镜像环境安装须知与 `onRetry` 用法。

## [0.1.0-alpha.1] - 2026-12-08

- 初始化 TypeScript 客户端接入包（npm 包 `quanttide-auth`）：`AuthClient` 登录（含唤醒重试 3×3s）、token 本地存储（默认 localStorage，可注入）、JWT 身份解析（sub，兼容 user_id/userId）、账号信息与改昵称/改密码。
- 母本为 auth lite `authService.ts` 与 `accountApi.ts`，契约见 docs/dev-guide/toolkit-contract.md「客户端接入」节。
