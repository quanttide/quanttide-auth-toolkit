# 用户指南

身份云解决的是「这个请求是谁、他能做什么」。resource server 收到请求时，先确认凭据对应的主体，再决定放行、拒绝还是向上游报错。本库把每个接入方都要重写一遍的这段判断收进包。

这份指南面向 resource server 的接入方。静态站与 Flutter 客户端直接调身份云的公开端点，不持有服务端密钥，走各语言客户端包，不在这里展开。

下面按一个请求从进来到返回的顺序，把涉及的概念逐个讲清；Go 的具体接线放在后面的分篇。

## 第一步 先分清三个角色

authorization server 是身份云 `qtcloud-auth`，负责登录、注册、验证码和签发 access token，也是账号与长期访问令牌的归属方。

resource server 是接入方，例如 `qtcloud-pay`、`qtcloud-learn`，负责保护本域 API。

toolkit 是两侧之间的接入库，只做 resource server 侧的身份校验、claims 标准化、权限与属主判断、服务间凭据。它不签发用户令牌，不存账号，也不接管接入方的数据库与授权策略。

## 第二步 看清请求带的是哪种凭据

请求通过 `Authorization: Bearer <token>` 带凭据。凭据有三种。

access token 由身份云在登录后签发，是短期的 JWT，带签名，可以用身份云公钥本地验签，也可以发给身份云远程校验。

personal access token（PAT）以 `qtpat_` 开头，是长期不透明串，在身份云 `/tokens` 上创建。它没有可验的签名，只能走远程校验；撤销后立即失效。

service token 是 resource server 之间调用时用的 HS256 JWT，由调用方用共享的 `SECRET_KEY` 签发，只在本域服务间使用，不面向用户。

先看 token 能不能本地验签，决定了下一步能走哪条路。

## 第三步 选一种身份校验方式

远程校验把凭据发给身份云的 `GET /userinfo`，由身份云回答「这个 token 是谁」。access token 与 PAT 都走这一条；toolkit 不做缓存，撤销即时生效；代价是每个受保护请求多一次往返。

本地验签用公钥或共享密钥自己验 JWT 的签名并读取 claims。它少一次往返，但只覆盖 access token：PAT 没有签名，验不了；撤销也不会即时反映。

判据只有一句：请求上可能出现 `qtpat_` 开头的 PAT，就必须走远程校验；确认只接 access token，并且手里已有公钥或共享密钥，才够条件走本地验签。

两种方式并列，不互相封装。把两者合并成一个统一接口，要么强迫远程校验多一次往返，要么强迫本地验签接不了 PAT。

## 第四步 从校验结果里读身份与 claims

身份校验成功后，最要紧的是 `sub`。它是唯一可信的用户标识，兼容历史令牌里的 `user_id`、`customer_id`；落库主键、资源归属与审计都应以它为准，不要拿用户名、邮箱或昵称当主键。

`exp` 必须存在且未过期，resource server 必须校验。`iat` 是签发时间，`jti` 是令牌唯一标识，用于日志与排障。

`iss` 与 `aud` 是签发方与受众。当前身份云签发的令牌可能为空或缺省；只有 resource server 配置了期望值时才强校验，这是兼容窗口，不是永久放宽。

`roles` 与 `permissions` 是令牌自带的授权信息，下一节展开。

## 第五步 分清认证、权限与属主

认证回答「是谁」，授权回答「能做什么」，属主回答「这条资源归不归他」。三者不能混在一起。

`roles` 是平台或本域角色，粒度较粗。身份云当前只有 `admin` 一个角色有明确语义：判后台入口就看它，普通账号应当得到 403。服务里不要另维护一份管理员名单。

`permissions` 是显式权限动作，例如 `account:read`、`payment:write`。角色到权限的映射、权限数据的来源与维护都归 resource server；toolkit 只提供 `rbac.PermissionChecker` 接口和适合角色少、变化慢的内存实现。

属主校验以 `sub` 为第一口径。资源记录里保存创建者或归属者的主体 ID，请求进来后用 `sub` 与之比较；toolkit 的 `owner.MatchSubject` 会去掉两侧空白并要求非空相等，不要在业务侧再写一份。

默认 fail-closed：受保护路由没有明确通过规则时拒绝，不做「配置缺失就放行」。

## 第六步 用统一语义拒绝

身份或权限判断失败时，状态码要区分清楚。

- 没带凭据、凭据无效、过期或撤销，返回 401；
- 已认证但权限不足，返回 403；
- 权限存储或 checker 自身异常，返回 500，不能降级放行；
- 身份云不可达、超时、返回无法解析的内容，返回 502，也不能放行。

远程校验的包把对外错误码固定为 `authorization_required`、`token_revoked`、`token_expired`、`auth_upstream_unavailable`，响应体是两层 `{"error":{"code":"...","message":"..."}}`。本地验签的中间件用一层 `{"error":"..."}`，码分别是 `unauthorized`、`forbidden` 与 `permission lookup failed`。两套口径各自一致，选一套即可，混用就在外层改写一次。

401 与 403 必须带 `WWW-Authenticate`（RFC 6750 §3）。没带凭据时只写 `Bearer`，不附错误信息；凭据无效、过期或撤销附 `error="invalid_token"`；已认证但权限不足附 `error="insufficient_scope"`。头里的 `error_description` 只放 ASCII，中文文案留在响应体里，避免严格的 OAuth 客户端解析失败。

远程校验里未知错误一律按上游故障处理，不得降级为放行。

## 第七步 准备密钥与配置

远程校验只需要知道身份云基址。接入方的 API 网关基址放在 `AUTH_API_BASE_URL` 里，身份云在网关下的 `/qtcloud-auth`；默认网关是 `https://api.quanttide.com`。

本地验签还要准备公钥或密钥。RS256 的 access token 需要身份云公钥，来源三选一：静态 JWK/JWKS（`AUTH_JWT_PUBLIC_JWK`）、静态 PEM（`AUTH_JWT_PUBLIC_PEM`），或远程 JWKS（`AUTH_JWKS_URL`）。身份云目前没有发布 JWKS 端点，所以远程 JWKS 现在没有可取的公钥，实际要人工分发 PEM。

HS256 的 service token 用 `SECRET_KEY`，签发方与校验方共享同一串密钥。生产环境至少要配置 `SECRET_KEY`；走本地验签时，还要配置一种身份云公钥来源。

`AUTH_JWT_ISSUER` 与 `AUTH_JWT_AUDIENCE` 可选：留空就不校验 `iss` / `aud`，填了就按期望值强校验。

验签算法只接受明确支持的 RS256 与 HS256，拒绝 `none` 与未知算法。

## 第八步 再落到具体语言

概念到这里就齐了。Go 的接线按主题分篇：

- [远程校验：userinfo](remote-verify.md) —— 默认方式，含一个可编译的最小文件
- [本地验签](local-verify.md) —— 自己验 JWT，含中间件与服务间凭据
- [安装与版本](install.md) —— `go get`、版本与升级
- [Go API 参考](../api-references/go.md) —— 函数签名、结构体字段与错误码

TypeScript 与 React 绑定包的接法以各自包的 README 为准，尚未写成指南。
