# Changelog

## [Unreleased]

### 变更

- `dev-guide/` 收敛为 `concepts.md`，删除 `requirements.md`、`specification.md`、`toolkit-contract.md`；用户指南改为引用概念，只讲接入路径。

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
