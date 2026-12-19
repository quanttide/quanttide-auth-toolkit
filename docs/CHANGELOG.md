# Changelog

## [0.1.0] - 2026-12-15

### Added
- Go SDK 正式版提供失败映射、挑战头处理与基址派生等能力

### Changed
- Go SDK 统一术语与文档描述方式，结束 alpha 与 beta 版本系列的迭代
- TypeScript 端默认地址不再读取带 `VITE_` 前缀的环境变量

### Fixed
- TypeScript 端登录凭证错误兼容 `400 invalid_grant`（RFC 6749 §5.2），同时保留对旧版 `401` 的兼容

## [Unreleased]

### Added
- Go 文档同步 `v0.1.3`：最低 Go 版本由 `1.26.4` 降至 `1.18`，API 无变化
- Go 文档同步 `v0.1.2`：JWKS 未知 `kid` 刷新与 stale-on-error、多块/PKCS1/base64/文件公钥加载、`identity.ErrorMapper` 自定义错误映射

## [0.1.0-beta.3] - 2026-12-12

### 变更

- 删除 MyST TOC 里的「Go 接入指南」分组，Go 分篇直接归入用户指南。
- 将「开发指南」调整到「API 参考」前面，首页与文档目录同步。

## [0.1.0-beta.2] - 2026-12-12

### 新增

- 新增 `api-references/typescript.md` 与 `api-references/react.md`：补齐 `quanttide-auth`、`react-quanttide-auth` 的类、方法、类型、失败语义与端点映射。

### 变更

- 站点首页与 MyST TOC 的 API 参考加入 TypeScript、React。

## [0.1.0-beta.1] - 2026-12-12

### 变更

- `dev-guide/` 收敛为 `concepts.md`，删除 `requirements.md`、`specification.md`、`toolkit-contract.md`。
- `concepts.md` 成为 dev-guide 唯一概念来源，覆盖角色、令牌、claims、校验方式、权限与资源所有者、失败语义、公钥与算法、配置面、兼容窗口。
- 用户指南去掉概念表与重复定义，改为引用概念，只讲「令牌判别 → 校验方式 → claims → 权限与所有者 → 失败 → 配置 → 实现」的接入路径。
- 同步更新 `AGENTS.md`、`CONTRIBUTING.md`、`README.md` 与站点导航中的文档路径。

## [0.1.0-alpha.1] - 2026-12-12

### 新增

- 新增 `api-references/go.md`：Go 各包的函数签名、结构体字段、错误码与对外失败语义。
- 新增 Go 用户指南分篇：安装与版本、远程校验、本地校验。
- 新增 `dev-guide/`：接入需求、API 与领域模型规格、toolkit 契约从 `docs/` 根移入。

### 变更

- 站点首页与 MyST TOC 按用户指南、API 参考、开发指南重组。
- 用户指南改为按请求生命周期逐步解释角色、凭据、校验方式、claims、权限、失败语义与密钥配置，不再只讲 Go 接入。
- 删除 Go 接入指南总览页：选型说明并入用户指南入口，最小接法并入远程校验。
- 文档站部署工作流由 `docs/**` 变更触发。
