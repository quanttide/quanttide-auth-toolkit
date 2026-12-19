# STATUS

quanttide-auth-toolkit 各 scope 的当前状态快照（2026-12-19）。版本事实源在各 scope 的 tag 与 CHANGELOG；本文件只做快照，过时即刷新。

> 最新提交：`4e40fc7` release(go): 0.1.3——最低 Go 版本降至 1.18
> 工作区：干净

## 各 scope

| scope | 目录 | 技术栈 / 制品 | 版本 | 最新 tag | 发布 / 部署 | 现状 |
|:--|:--|:--|:--|:--|:--|:--|
| `go` | `packages/go` | Go（模块 `github.com/quanttide/quanttide-auth-toolkit/packages/go`） | `0.1.3` | `go/v0.1.3`（模块别名 tag `packages/go/v0.1.3`） | `release-go.yml`（`go/*` tag → quality-gates + 创建模块别名 tag） | 已发 0.1.3 正式版：最低 Go 版本由 `1.26.4` 降至 `1.18`，API 与行为无变化。能力：`pkg/identity`（userinfo 校验 + 失败语义映射 + `WWW-Authenticate` + 可叠加错误映射）、`pkg/tokenverify`、`pkg/jwks`（可选刷新与保活）、`pkg/middleware`、`pkg/rbac`、`pkg/owner`、`pkg/servicetoken` |
| `typescript` | `packages/typescript` | TypeScript（npm `quanttide-auth`） | `0.1.2` | `typescript/v0.1.2` | `release-typescript.yml`（`typescript/*` tag → npm publish） | 已发 0.1.2，npm `latest` 已指向 0.1.2。登录凭证错误兼容 400 `invalid_grant`（同时兼容旧版 401），统一提示「账号或密码错误」；另 1 笔未发布提交仅涉及发布 workflow 与 CHANGELOG 清理 |
| `react` | `packages/react` | TypeScript（npm `react-quanttide-auth`，React 绑定） | `0.1.2` | `react/v0.1.2` | `release-react.yml`（`react/*` tag → npm publish） | 已发 0.1.2，依赖精确锁定 `quanttide-auth@0.1.2`；另 1 笔未发布提交同上。`AuthProvider` / `useAuth`：登录态同步、`/userinfo` 拉取、401 自动退登录态、登录/注册/退出/重载 |
| `docs` | `docs` | MyST 文档站 | `0.1.0-beta.3` | `docs/v0.1.0-beta.3` | GitHub Pages（`deploy-docs.yml`，main 推 `docs/**` 触发）：<https://quanttide.github.io/quanttide-auth-toolkit/> | 待发布：文档同步 Go `v0.1.2`（已随 main 触发部署） |
| `(root)` | `.` | 仓级文件（AGENTS.md、CHANGELOG、CONTRIBUTING、LICENSE） | `0.1.0-beta.1` | `v0.1.0-beta.1` | — | 待发布：仓级改动累积未打 tag |

## 本轮已发（2026-12-19）

- `go/v0.1.3`：正式版，最低 Go 版本由 `1.26.4` 降至 `1.18`，API 与行为无变化。
- `go/v0.1.2`：正式版，收口 `0.1.2-alpha.1`；新增 JWKS 未知 `kid` 刷新与 stale-on-error、多块/PKCS1/base64/文件公钥加载、`identity.ErrorMapper`。

## 上一轮已发（2026-12-15）

- `go/v0.1.1`：正式版，收口 `0.1.1-beta.1`；`pkg/identity` 失败映射、挑战头与基址派生按正式版维护。
- `typescript/v0.1.2`（npm `quanttide-auth@0.1.2`）：登录凭证错误兼容 400 `invalid_grant`（RFC 6749 §5.2，旧版 401 仍兼容）。
- `react/v0.1.2`（npm `react-quanttide-auth@0.1.2`）：依赖升 `quanttide-auth@0.1.2`。
- 说明：两个 v0.1.2 的 release workflow 的 `quality-gates` 与 `publish` 均成功（npm 已收到包），仅末尾 `Verify tarball installable` 因 npm CDN 传播超过 10 分钟轮询窗口判失败；该步已在 `d9fa113` 移除（不占 runner），publish 改为幂等（版本已存在则跳过）。

## 已知事项 / 待办

- **`packages` 幽灵 scope**：`qtcloud-devops release status` 会把历史 `packages/go/*` 模块别名 tag 解析成额外的 `packages` scope 并显示「版本冲突」；属工具对旧标签命名的解析遗留，不影响 `go` / `typescript` / `react` / `docs` 的正常发布。
- **Go 下游已升级至 `v0.1.1`**：`qtcloud-read`、`qtcloud-consult`、`qtconsult`、`qtcloud-course`、`qtclass`、`qtdata`、`qtcloud-pay`、`qtadmin` 均已升级，失败映射、挑战头与基址派生收进包，并各自跑通 `go vet` / `go build` / `go test`；`qtcloud` provider 已升级至 `v0.1.2`，验证 JWKS 刷新保活、公钥加载扩展与 `ErrorMapper`。
- **`qtcloud-agent` 待迁移**：其 `internal/auth/jwt.go` 因旧工具链无法满足 `1.26.4` 而自写 RS256；`v0.1.3` 已把最低版本降至 `1.18`，可改用 `pkg/tokenverify` 并删除自实现。
- **docs 待发**：2 笔文档提交未打 `docs/v*` tag，但 main 已触发 Pages 部署。
- **设计准则**：`AGENTS.md` 规定「尽可能集中封装」——两个以上使用方需一致的策略/文案/失败语义/存储约定归包；改行为须同步概念文档；改包必须跑绿（TS：`npm ci && npm run typecheck && npm test && npm run build`；Go：`go test ./...`）。
