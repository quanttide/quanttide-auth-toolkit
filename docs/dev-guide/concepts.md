# 概念

本页是 dev-guide 的唯一入口，定义接入身份云时反复出现的角色、令牌、claims、校验方式、权限、失败语义与配置。原需求、规格与契约三篇的内容收口到这里；对外行为以本页为准。用户指南只讲接入时的判断顺序，具体 Go 实现见 [API 参考](../api-references/go.md) 与 [用户指南分篇](../user-guide/index.md)。

## 角色与边界

authorization server 是身份云 `qtcloud-auth`，负责登录、注册、验证码、签发 access token，并维护账号与 personal access token。

resource server 是接入方，例如 `qtcloud-pay`、`qtclass`，负责保护本域 API。

toolkit 是 resource server 侧的接入库，封装令牌校验、claims 规范化、权限与资源所有者判断、服务间令牌。它不签发用户令牌、不存账号、不接管接入方的数据库与授权策略。

客户端（静态站、Flutter）是 authorization server 的直接调用方，只走公开端点，不持有 secret。客户端接入的端点与失败语义以各语言包的 README 为准；resource server 不实现登录。

## 令牌

请求通过 `Authorization: Bearer <token>` 携带令牌。resource server 可能遇到三种。

access token 由 authorization server 在登录或注册后签发，是短期 JWT，RS256 签名。它可以用身份云公钥本地校验，也可以发给 `/userinfo` 远程校验。

personal access token（PAT）以 `qtpat_` 开头，是长期不透明令牌（opaque token），在身份云 `/tokens` 上创建，明文只返回一次，可撤销，`expires_in_days=0` 表示不过期。它没有签名，只能远程校验。

service token 是 resource server 之间调用时用的 HS256 JWT，由调用方用共享的 `SECRET_KEY` 签发，只在本域服务间使用，不面向用户。签发与校验共用同一串密钥。

refresh token 由 authorization server 管理，用于换取新的 access token；resource server 不直接接收，也不校验。

## Claims

access token 与 service token 的 payload 是一组 claims。toolkit 把它们规范化为同一组语义。

`sub` 是 subject（主体）ID，唯一可信的用户标识，兼容历史 `user_id` / `customer_id`；规范化顺序是 `sub` → `user_id` → `customer_id`，取第一个非空值，三者都空则身份无效。

`exp` 是过期时间，必须存在且未过期；缺失不是永不过期，而是无效令牌。

`iat` 是签发时间，`jti` 是令牌唯一 ID，用于日志与排障。

`iss` 是签发方，`aud` 是受众，支持字符串或字符串数组。当前身份云可能为空或缺省；只有 resource server 配置了期望值时才强校验。兼容窗口的结束条件是身份云稳定签发这两个 claim：一旦配置，空值或不匹配都必须拒绝。

`roles` 是平台或本域角色，字符串数组，也兼容空格分隔字符串；当前只有 `admin` 有平台语义。`permissions` 是显式权限列表，例如 `account:read`、`payment:write`。

## 校验方式

远程校验把令牌发给 `GET <身份云基址>/userinfo`，请求头是 `Authorization: Bearer <token>`。access token 与 PAT 都走这一条；toolkit 不做缓存，撤销即时生效；代价是每个受保护请求多一次往返。成功时返回 `/userinfo` 账号对象，`sub` 在顶层，其余字段有 `username`、`email`、`phone`、`nickname`、`picture`、`role`、`updated_at`；失败时按上游错误语义映射。

本地校验用公钥验 access token 的 RS256 签名，或用共享密钥验 service token 的 HS256 签名，然后直接读取 JWT claims。它少一次往返，但只覆盖 JWT：PAT 没有签名，验不了；撤销也不会即时反映。`SECRET_KEY` 只用于 service token，不能验 RS256 access token。

两种方式并列，不互相封装。判据是：请求上可能出现 `qtpat_` 开头的 PAT，就必须远程校验；确认只接 access token，并且手里已有公钥，才够条件本地校验。service token 不走 `/userinfo`，由校验方用 `SECRET_KEY` 本地验 HS256。

## 权限与资源所有者

认证回答「是谁」，授权回答「能做什么」，资源所有者回答「这条资源归不归他」。

`roles` 是粗粒度角色，当前只有 `admin` 有平台语义：判后台入口就看它，普通账号返回 403。`permissions` 是显式权限动作。角色到权限的映射、权限数据的来源与维护归 resource server；toolkit 只提供 `rbac.PermissionChecker` 接口和内存实现，不读库，也不知道谁是管理员。

middleware 先看令牌里的 `permissions`，命中直接放行；空数组或没命中再查权限数据源。两边都有也不合并，先命中的为准。

资源所有者校验以 `sub` 为第一口径：资源记录保存创建者或归属者的 `sub`，请求进来后用 `sub` 比较；`ownerID` 由接入方从自己的库查出，toolkit 不读业务数据。`owner.MatchSubject` 只做字符串比较，去空白后要求非空相等。

默认 fail-closed：受保护资源没有明确通过规则时拒绝，配置缺失也不放行。

## 失败语义

身份或权限判断失败时，状态码分开表达：

- 没带令牌、令牌无效、过期或撤销：401。
- 已认证但权限不足：403。
- 权限数据源或 checker 自身异常：500。
- 身份云不可达、超时、返回无法解析：502。

远程校验的对外码固定为 `authorization_required` / `token_revoked` / `token_expired`（401）与 `auth_upstream_unavailable`（502），响应体两层 `{"error":{"code":"...","message":"..."}}`；`message` 是固定中文文案，判断只用 `code`。默认换算不随接入方变化；接入方有领域错误（如 403、租户缺失）时，可在包提供的映射器上叠加自定义规则，规则先于默认映射匹配，挑战头仍按状态码由包统一生成。

本地校验 middleware 的对外码是 `unauthorized`（401）、`forbidden`（403）、`permission lookup failed`（500），响应体一层 `{"error":"..."}`，没有 `code` 字段。

401 与 403 必须带 `WWW-Authenticate`（RFC 6750 §3）：没带令牌时只写 `Bearer`；令牌无效、过期或撤销写 `Bearer error="invalid_token", error_description="..."`；权限不足的 403 写 `Bearer error="insufficient_scope", error_description="..."`。`error_description` 只放 ASCII，中文文案留在响应体。500 与 502 不是认证挑战，不带这个头。

未知错误不得降级为放行；远程校验里按上游故障处理。

## 公钥与算法

本地校验只接受明确支持的算法：RS256 与 HS256。`none` 与未知算法一律拒绝。

RS256 用于 authorization server 签发的 access token，公钥来源三选一：静态 JWK/JWKS JSON、静态 RSA 公钥 PEM、远程 JWKS。三个来源可以同时配置，按 JWK、PEM、远程 JWKS 的顺序依次尝试，任一来源验过就通过，全部失败才判无效；来源格式解析失败在构造 verifier 时直接报错。PEM 支持多块与 PKIX / PKCS1，也可经 base64(PEM) 或文件路径加载。

远程 JWKS 默认按 TTL 缓存，拉取失败时本次验签失败；可显式启用未知 `kid` 触发刷新与拉取失败时继续使用已有缓存，并配置最小刷新间隔。刷新与保活默认关闭，开启后不改变未配置使用方的行为。

身份云当前没有发布 JWKS 端点，所以远程 JWKS 现在没有可取的公钥；实际做法是向身份云维护者索取 PEM，或从部署配置导出，人工注入环境变量或 KMS / secret manager，轮换时替换并重启进程。

HS256 用于 service token，密钥来自 `SECRET_KEY`，用足够长的随机串（建议至少 32 字节），不要写进代码或日志。

## 配置面

`SECRET_KEY` 签发与校验 service token，生产必填。

`AUTH_JWT_PUBLIC_JWK` 填完整 JWK 或 JWKS JSON；`AUTH_JWT_PUBLIC_PEM` 填完整 RSA 公钥 PEM；`AUTH_JWKS_URL` 填远程 JWKS 地址。至少配置一种，供 RS256 access token 本地校验。

`AUTH_JWT_ISSUER`、`AUTH_JWT_AUDIENCE` 非空时强校验 `iss` / `aud`；留空跳过。

`AUTH_API_BASE_URL` 是 Go 远程校验用的 API 网关基址，不带 `/qtcloud-auth`；默认 `https://api.quanttide.com`，派生出的身份云基址是 `https://api.quanttide.com/qtcloud-auth`。

`ADMIN_TOKEN` 不属于 toolkit：它用于身份云运维通道 `/admin/*`，resource server 不读这个变量。

生产至少要配置 `SECRET_KEY`；走本地校验时还要配置一种身份云公钥来源。两者互不替代：`SECRET_KEY` 只给 service token，公钥只给 access token。

## 兼容窗口

当前身份云与标准 OIDC 还有几处差距：access token 的 `iss` 可能为空、`aud` 可能缺失；没有发布 `/.well-known/jwks.json`；PAT 是不透明令牌，只能远程校验。resource server 在未配置期望值时跳过 `iss` / `aud`，一旦配置就严格校验；本地校验需要人工分发公钥 PEM；请求上可能出现 PAT 时选远程校验。这些是兼容窗口，不是长期放宽。
