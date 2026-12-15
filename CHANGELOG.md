# Changelog

## [0.1.2] - 2026-12-15

### Added
- TypeScript 账号信息补充 email_verified / is_active / updated_at 字段，并新增发送验证码与验证邮箱方法
- 新增 STATUS.md，用于记录各 scope 的状态快照
- 在包内 CHANGELOG 中补充预发布版本的版本节，并在发版流程中明确「预发布不许跳版本」的约束

### Changed
- TypeScript 与 React 包版本升至 0.1.2，React 对 quanttide-auth 的依赖同步升至 0.1.2
- Go 侧完成 0.1.1 正式版的收尾，失败映射、挑战头与基址派生按正式版规范维护，术语与文档说明统一
- TypeScript 默认服务地址不再读取带 VITE_ 前缀的环境变量
- 优化 CI 发布流程：预发布版本按阶段分配 dist-tag，且不占用 latest；已发布版本会被幂等跳过；并移除 tarball 轮询校验
- 调整文档结构：将开发指南移至 API 参考之前，并对示例数据脱敏

### Fixed
- 修复登录凭证错误处理，兼容 400 invalid_grant 响应，并兼容旧版 401
- 停用提示改为本地化文案
- 清理 0.1.2 CHANGELOG 中的重复段落

### Removed
- 移除 MyST 目录中的 Go 接入指南分组

## [Unreleased]

### Fixed

- 登录凭证错误兼容 RFC 6749 的 400 `invalid_grant`（服务端 token 端点错误码对齐后由 401 改为 400），同时保留旧版 401 识别；登录失败仍提示「账号或密码错误」。

## [0.1.1] - 2026-12-14

### Changed

- TypeScript 包的默认地址不再读 `VITE_` 前缀变量（仓库约定禁止该前缀）：改为 `QTCLOUD_AUTH_BASE_URL`；未注入时按模式取——开发模式 `http://localhost:8080`，正式构建 `https://api.quanttide.com/qtcloud-auth`。
- 本版收口 `0.1.1-alpha.1`；`0.1.0-alpha.8`、`0.1.0-beta.2` 两个号低于已发布的 `0.1.0`，npm 上装不到，不再续用。

## [0.1.1-alpha.1] - 2026-12-14

### Changed

- TypeScript 包的默认地址不再读 `VITE_` 前缀变量（仓库约定禁止该前缀）：改为 `QTCLOUD_AUTH_BASE_URL`；未注入时按模式取——开发模式 `http://localhost:8080`，正式构建 `https://api.quanttide.com/qtcloud-auth`。
- 版本线接在 `0.1.0` 之后：`0.1.0-alpha.8`、`0.1.0-beta.2` 两个号低于已发布的 `0.1.0`，npm 上装不到，不再续用。

## [0.1.0-beta.1] - 2026-12-12

### 文档

- 新增 `AGENTS.md` 与 `CONTRIBUTING.md`，确立设计准则「尽可能集中封装，减少整个系统的复用成本，提高系统表现一致性」——两个以上使用方需一致的策略/文案/失败语义/存储约定归包，单站界面留在使用方；出现第二个使用方即判断，不等第三个。
- 根 `README.md` 收敛为仓库级概览，只保留 scope 列表与文档站入口，不再展开各 scope 内部路径、示例与发布机制。

### 变更

- 仓库许可由 CC BY 4.0 改为 Apache-2.0：`LICENSE` 与 README 许可说明同步。
- 新增根与 Go 包 CHANGELOG，补齐发布质量门所需版本条目。
- Go 包发 `0.1.1-alpha.1` / `0.1.1-alpha.2`：失败映射收进 `pkg/identity`（`HTTPError` / `WriteHTTPError`），401/403 补 `WWW-Authenticate`，新增 `AuthBaseURL`。
- 文档站发 `docs/v0.1.0-beta.1` / `docs/v0.1.0-beta.2`：概念收敛、用户指南重构、补齐 TypeScript/React API 参考。

## [0.1.0-alpha.7] - 2026-12-08

- TypeScript 客户端包升 `0.1.0-alpha.7`：新增长期访问令牌的 `createToken` / `listTokens` / `revokeToken`。

## [0.1.0-alpha.6] - 2026-12-08

- TypeScript 客户端包升 `0.1.0-alpha.6`：新增 `AuthClient.register()`（注册即进登录态，失败文案本地化），站点不再自写注册与报错映射表。

## [0.1.0-alpha.5] - 2026-12-08

### 新增

- `packages/react/`：React 绑定包 `react-quanttide-auth`（`0.1.0-alpha.1`）——`AuthProvider` + `useAuth`，管理登录态装载、`/userinfo` 拉取、401 自动退登录态、登录/退出同步；框架一套、语言核心一套，依赖 `quanttide-auth`，Go/Flutter 侧不装。配套 `release-react.yml`（`react/vX.Y.Z` 触发）。

## [0.0.1] - 2026-09-13

- 初始化身份云接入契约文档：需求、API 与领域模型规格、toolkit provider/client 契约。
- 初始化 Go 基础库：JWT/JWK/PEM 验签、claims 标准化、HTTP 身份注入、RBAC、属主校验和服务间凭据。
- 发布 Go 子目录模块 tag `packages/go/v0.0.1`。
