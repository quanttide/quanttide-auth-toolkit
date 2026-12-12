# 身份云接入需求

## 背景

身份云已经提供统一账号能力，但各接入方在接入时仍需要手工完成 JWT 公钥配置、claims 口径对齐、权限模型落库、属主判断和服务间凭据处理。当前主要问题不是认证服务缺失，而是缺少一套便捷、稳定、可复用的 resource server 接入方案。

`quanttide-auth-toolkit` 的定位是 authorization server 与 resource server 之间的协议库：接入方安装库并完成少量环境变量配置，即可获得统一的身份校验与权限校验。

## 接入方

| 接入方 | 状态 | 需要能力 |
|--------|------|----------|
| `qtclass`、`qtadmin`、`qtconsult`、`qtdata` | 已接入，用 `pkg/identity` | userinfo 校验、claims 注入、权限与属主判断 |
| `qtcloud-pay` | 已接入，用 `pkg/tokenverify` + `pkg/servicetoken` | RS256 验签、服务间令牌签发、RBAC、属主校验 |
| 后续接入方 | 待接入 | 登录后访问保护、权限检查、服务间调用凭据 |

## 接入能力清单

1. 登录与注册仍由 `qtcloud-auth` 提供，resource server 不自行实现认证服务。
2. 业务 API 接收 `Authorization: Bearer <token>`，校验通过后把标准身份写入请求上下文。
3. resource server 可按本域权限检查 `roles` / `permissions`，匿名为 401，已认证但无权限为 403。
4. 资源属主校验以 `sub` 为第一口径，兼容历史 `user_id` / `customer_id` claims。
5. 服务间凭据使用服务端强随机密钥签发 HS256 token，仅用于本域服务调用。
6. 公钥获取支持静态 JWK/JWKS、PEM 和远程 JWKS，先兼容现状，再逐步收敛到 JWKS 端点。

## qtcloud-pay 手工接入实录

`qtcloud-pay` 在 2026-09-02/03 完成生产阻塞项 F1 的手工接入，形成了可泛化的样板：

- 从 `qtcloud-auth` 导出 RS256 公钥，再以 `AUTH_JWT_PUBLIC_JWK` 静态注入支付服务。
- `qtcloud-auth` 当前 access token 的 `iss` 为空、无 `aud`，支付侧只能把 `AUTH_JWT_ISSUER` / `AUTH_JWT_AUDIENCE` 设为可选校验。
- 支付账户属主按 `sub == customer_id` 对齐，兼容历史 `user_id` / `customer_id` claims。
- 支付侧保留本域 RBAC 三表：`Role`、`RolePermission`、`UserRole`。
- 权限中间件默认 fail-closed：受保护路由匿名 401，无权限 403；`GET /health` 公开。
- 服务端自签凭据使用 `SECRET_KEY` 生成 HS256 token，避免账号系统异常时打开匿名通道。

这些步骤证明接入链路可行，也暴露了重复手工成本：每个云都要重复写 JWK 解析、JWT 验签、claims 宽容解析、HTTP 中间件和服务 token 逻辑。

## 非目标

- 本任务不修改 `qtcloud-auth` 服务端。
- toolkit 不接管接入方的数据库模型和本域授权策略。
- toolkit 不在第一版定义完整 OAuth/OIDC server 行为，只定义 resource server 接入契约。

## 开放问题

- `quanttide-auth-toolkit` 当前仓库许可证为 CC BY 4.0，`quanttide-pay-toolkit` 为 Apache 2.0，代码库许可证是否对齐需由黎想/果总确认。
- `qtcloud-auth` 是否补充标准 JWKS 端点、非空 `iss` 和 `aud`，在规格文档记录为后续服务端改造建议。
