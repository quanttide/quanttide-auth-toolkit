# Changelog

## [0.1.2] - 2026-12-15

### Changed
- 升级 `quanttide-auth` 依赖至 0.1.2

### Fixed
- TypeScript 类型定义中的登录凭证错误处理新增对 400 `invalid_grant`（RFC 6749 §5.2）的兼容，并保留对旧版 401 的支持

## [Unreleased]

- 依赖升 `quanttide-auth` `0.1.2`：登录凭证错误兼容 400 `invalid_grant`（兼容旧版 401）。

## [0.1.1] - 2026-12-14

- 依赖固定 `quanttide-auth` `0.1.1`（精确版本，不给范围）：该版默认地址读 `QTCLOUD_AUTH_BASE_URL`，不再读 `VITE_` 前缀变量。
- 版本线接在 `0.1.0` 之后；`0.1.0-alpha.8`、`0.1.0-alpha.9` 两个号低于已发布的 `0.1.0`，npm 上装不到，不再续用。

## [0.1.0-alpha.9] - 2026-12-13

- 依赖对齐 `quanttide-auth` `0.1.0-beta.2`（精确锁定：正式版 0.1.0 已存在，用 `^` 会解析回不含新方法的旧包）。

## [0.1.0-alpha.8] - 2026-12-13

- 依赖 `quanttide-auth` 精确锁定 `0.1.0-alpha.8`（正式版 0.1.0 已存在，用 `^` 会解析回旧包），`UserInfo` 随 SDK 带上 `email_verified` / `is_active` / `updated_at`。

## [0.1.0] - 2026-12-09

首个正式版，包内容与 `0.1.0-alpha.2` 一致，无新增变更。`AuthProvider`、`useAuth`（含 `register`）与可注入 `client` 自本版起按正式版维护。

## [0.1.0-alpha.2] - 2026-12-08

- 新增 `useAuth().register(username, password)`：注册成功即进登录态并拉账号信息；失败抛 `AuthError`（包内已本地化），站点不再自写注册流程
- 依赖升 `quanttide-auth@^0.1.0-alpha.6`；测试 10/10

## [0.1.0-alpha.1] - 2026-12-08

React 绑定层单独成包（框架一套、语言核心一套）：依赖 `quanttide-auth`，Go/Flutter 侧不装。

- `AuthProvider`：登录态收成全站唯一来源——装载时读 token 并拉 `/userinfo`；401 视为 token 失效，自动清 token 退回未登录态；网关 5xx 保留登录态并给 `infoError`
- `useAuth()`：取 `token`/`info`/`infoError`/`login`/`logout`/`reload`；`login` 透传 `onRetry`（唤醒重试进度）与失败 `AuthError`，显示文案归调用方
- `client` 可注入自定义 `AuthClient`（测试注入 MemoryStorage、多套账号体系并存）
- 母本为三个站点各自手写的登录态上下文（qtclass lite 的 `AuthProvider`/`useAuth`、qtcloud-auth lite 与 qtdata lite 的页内状态），测试 8/8
