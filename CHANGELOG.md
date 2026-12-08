## [0.1.0-alpha.7] - 2026-12-08

- TypeScript 客户端包升 `0.1.0-alpha.7`：新增长期访问令牌的 `createToken` / `listTokens` / `revokeToken`。

## [0.1.0-alpha.6] - 2026-12-08

- TypeScript 客户端包升 `0.1.0-alpha.6`：新增 `AuthClient.register()`（注册即进登录态，失败文案本地化），站点不再自写注册与报错映射表。

## [0.1.0-alpha.5] - 2026-12-08

### 新增

- `packages/react/`：React 绑定包 `react-quanttide-auth`（`0.1.0-alpha.1`）——`AuthProvider` + `useAuth`，管理登录态装载、`/userinfo` 拉取、401 自动退登录态、登录/退出同步；框架一套、语言核心一套，依赖 `quanttide-auth`，Go/Flutter 侧不装。配套 `release-react.yml`（`react/vX.Y.Z` 触发）。

## [Unreleased]

### 文档

- 新增 `AGENTS.md` 与 `CONTRIBUTING.md`，确立设计准则「尽可能集中封装，减少整个系统的复用成本，提高系统表现一致性」——两个以上使用方需一致的策略/文案/失败语义/存储约定归包，单站界面留在使用方；出现第二个使用方即判断，不等第三个。

# Changelog

## [Unreleased]

- 新增 TypeScript 客户端接入包 `packages/typescript`（npm 包 `quanttide-auth`）：`AuthClient` 登录（含冷启动唤醒重试 3×3s）、token 本地存储、JWT 身份解析、账号信息与改昵称/改密码；母本为 auth lite `authService.ts`/`accountApi.ts`，契约文档补「客户端接入」节。

- 仓库许可由 CC BY 4.0 改为 Apache-2.0：`LICENSE` 与 README 许可说明同步。
- 新增 Go 包发布工作流：使用 `go/vX.Y.Z` 人类 tag，CI 校验质量门并自动创建 `packages/go/vX.Y.Z` 模块别名 tag；历史 `packages/go/v0.0.1` 保留不变。
- 新增根与 Go 包 CHANGELOG，补齐发布质量门所需版本条目。

## [0.0.1] - 2026-09-13

- 初始化身份云接入契约文档：需求、API 与领域模型规格、toolkit provider/client 契约。
- 初始化 Go 基础库：JWT/JWK/PEM 验签、claims 标准化、HTTP 身份注入、RBAC、属主校验和服务间凭据。
- 发布 Go 子目录模块 tag `packages/go/v0.0.1`。
