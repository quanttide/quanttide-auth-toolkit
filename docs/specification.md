# 身份云 API 与领域模型规格

## 端点组织原则

参考授权图书馆中 Auth0 与 Firebase 的端点调研，本体系选择更接近 Auth0 的方式：

- OAuth/OIDC 协议端点作为稳定公共契约，不加业务版本前缀。
- 非协议业务端点按资源组组织。
- 管理 API 独立版本化，避免认证公共端点随管理能力演进而破坏兼容。

## qtcloud-auth 现状对齐

| 能力 | 当前端点 | 规格判断 |
|------|----------|----------|
| 密码/短信换 token | `POST /oauth/token` | 保留，属于稳定协议端点 |
| 用户注册 | `POST /oauth/register` | 现状兼容；后续可评估归入账号资源组或管理 API |
| 短信验证码 | `POST /oauth/sms/send`、`POST /verification-codes` | 建议统一为资源组端点，保留旧端点兼容 |
| 用户信息 | `GET /userinfo` | 保留，符合 OIDC 习惯 |
| 管理用户/组织/权限 | 暂未统一 | 建议使用 `/api/v1/*` 管理 API |

Auth0 的经验是：`/oauth/token` 与 `/userinfo` 这类协议路径稳定暴露，管理能力放在 `/api/v2/*`。Firebase 的经验是：所有端点使用 `/v1/accounts:action`，自解释但与标准 OAuth 路径差异较大。量潮身份云面向内部多业务云接入，优先采用协议端点稳定、业务管理端点版本化的折中方案。

## 建议端点

| 分类 | 端点 | 说明 |
|------|------|------|
| 协议 | `POST /oauth/token` | password、sms_code、refresh_token 等 grant |
| 协议 | `GET /userinfo` | 返回当前用户基础 claims |
| 发现 | `GET /.well-known/jwks.json` | RS256 公钥集合，用于自动轮换。**尚未实现**：身份云当前没有这个端点，走本地校验只能人工分发公钥 |
| 业务 | `POST /verification-codes` | 发送验证码，兼容短信/邮件通道 |
| 管理 | `GET /api/v1/users/{id}` | 管理 API 独立版本化 |
| 管理 | `GET /api/v1/orgs/{id}` | 组织管理 |
| 管理 | `PUT /api/v1/users/{id}/roles` | 用户角色绑定 |

## 领域模型

| 模型 | 语义 | 与现状关系 |
|------|------|------------|
| `User` | 账号主体，唯一标识写入 JWT `sub` | `qtcloud-auth` 已有用户与 `/userinfo` |
| `Org` | 组织或租户主体 | 后续补充 |
| `OrgUser` | 用户与组织的成员关系、组织内角色 | 后续补充 |
| `Token` | access token / refresh token / service token 的抽象 | access token 由 auth 签发；service token 可由 client provider 签发 |
| `Session` | 用户登录会话，管理 refresh token 生命周期 | 后续服务端完善 |
| `Role` | 本域或平台角色 | `qtcloud-pay` 已有 `admin/operator/viewer` |
| `Permission` | 本域权限动作，如 `account:read` | `qtcloud-pay` 已有权限矩阵 |
| `Principal` | 请求上下文中的已认证主体 | toolkit 标准化为 claims identity |

## Token Claims 规范

| claim | 必填 | 说明 |
|-------|------|------|
| `sub` | 是 | 用户或服务主体 ID；历史兼容 `user_id` / `customer_id` |
| `exp` | 是 | 过期时间，client provider 必须校验 |
| `iat` | 建议 | 签发时间 |
| `iss` | 建议 | 签发方；现状可为空，配置后强校验 |
| `aud` | 建议 | 受众；现状可缺失，配置后强校验 |
| `roles` | 可选 | 平台或本域角色 |
| `permissions` | 可选 | 显式权限列表 |
| `jti` | 建议 | token 唯一 ID |

## 与 Auth0 / Firebase 的取舍

- 采用 Auth0 风格的标准协议端点，减少业务云接入认知成本。
- 暂不采用 Firebase `accounts:action` 的全量自定义动作风格。
- 管理 API 版本化，协议端点不版本化。
- claims 语义对齐 OIDC 常见字段，但保留当前 `qtcloud-auth` 的空 `iss`、无 `aud` 兼容窗口。
