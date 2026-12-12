# 用户指南

身份云解决的是「这个请求是谁、他能做什么」。resource server 收到请求时，先确认请求携带的令牌（token）对应的 subject（`sub`），再决定放行、拒绝还是向上游报错。本库把每个接入方都要重写一遍的这段判断收进包。

这份指南面向 resource server 的接入方。静态站与 Flutter 客户端直接调身份云的公开端点，不持有服务端密钥，走各语言客户端包，不在这里展开。

下面按一个请求从进来到返回的顺序，把涉及的概念逐个讲清。本篇只讲概念与判断；函数签名、配置字段与 middleware 接入在 Go 分篇和 API 参考里，遇到需要落代码的地方会给出链接。

## 第一步 先分清三个角色

authorization server 是身份云 `qtcloud-auth`，负责登录、注册、验证码、签发 access token，并维护账号与 personal access token。

resource server 是接入方，例如 `qtcloud-pay`、`qtcloud-learn`，负责保护本域 API。

toolkit 是两侧之间的接入库，只做 resource server 侧的认证、claims 标准化、权限与资源所有者判断、服务间令牌。它不签发用户令牌，不存账号，也不接管接入方的数据库与授权策略。

## 第二步 看清请求带的是哪种令牌

请求通过 `Authorization: Bearer <token>` 带令牌。常见的有三种。

access token（访问令牌）由身份云在登录后签发，是短期的 JWT，带签名，可以用身份云公钥本地校验，也可以发给身份云远程校验。

personal access token（PAT）以 `qtpat_` 开头，是长期不透明令牌（opaque token），在身份云 `/tokens` 上创建。它没有可验的签名，只能走远程校验；撤销后立即失效。

service token（服务间令牌）是 resource server 之间调用时用的 HS256 JWT，由调用方用共享的 `SECRET_KEY` 签发，只在本域服务间使用，不面向用户。

先看 token 是否能本地校验：以 `qtpat_` 开头的 PAT 只能远程校验；其余 JWT 才可能本地校验，还要看手里有没有公钥。

## 第三步 选一种令牌校验方式

远程校验（`/userinfo` 端点）把令牌发给身份云的 `GET /userinfo`，由身份云回答「这个 token 是谁」。access token 与 PAT 都走这一条；toolkit 不做缓存，撤销即时生效；代价是每个受保护请求多一次往返。请求地址是身份云基址加 `/userinfo`，例如 `https://api.quanttide.com/qtcloud-auth/userinfo`，请求头是 `Authorization: Bearer <token>`。成功时返回 `/userinfo` 的账号对象，`sub` 在顶层，其余字段有 `username`、`email`、`phone`、`nickname`、`picture`、`role`、`updated_at`，字段清单见[远程校验](remote-verify.md)；失败时按上游错误码映射到第六步：上游 401 且响应体 `error` 字段为 `token_revoked` / `token_expired` 时映射到同名 code，其他 401/403 映射为 `authorization_required`，网络错误、超时、非 200/401/403 映射为 `auth_upstream_unavailable`。

本地校验用公钥自己验 access token 的 RS256 签名，或用共享密钥验 service token 的 HS256 签名，然后直接读取 JWT claims。它少一次往返，但只覆盖 JWT：PAT 没有签名，验不了；撤销也不会即时反映。`SECRET_KEY` 只用于 service token，不能验身份云的 RS256 access token；身份云 access token 用公钥验。本地校验只接受 JWT；如果请求可能带 `qtpat_`，就在接入前选远程校验。误把 PAT 送进本地校验时，middleware 按无效令牌返回 401 一层 `{"error":"unauthorized"}`，带 `invalid_token` 挑战头；不要在 middleware 里识别后再转发。本地校验的配置项与 middleware 接入见[本地校验](local-verify.md)。

service token 是本域服务间令牌，不走 `/userinfo`，由校验方用 `SECRET_KEY` 本地验 HS256。它不在「access token 还是 PAT」这条判据里。

判据只有一句：请求上可能出现 `qtpat_` 开头的 PAT，就必须走远程校验；确认只接 access token，并且手里已有身份云公钥，才够条件走本地校验。

两种方式并列，不互相封装。把两者合并成一个统一接口，要么强迫远程校验多一次往返，要么强迫本地校验接不了 PAT。

## 第四步 从校验结果里读身份与 claims

认证（authentication）成功后，最要紧的是 `sub`（subject，主体）。它是唯一可信的用户标识，兼容历史令牌里的 `user_id`、`customer_id`，标准化时按 `sub` → `user_id` → `customer_id` 取第一个非空值，三者都空则身份无效；落库主键、资源归属与审计都应以它为准，不要拿用户名、邮箱或昵称当主键。

本地校验返回 JWT claims，`exp` 必须存在且未过期，resource server 必须校验；`iat` 是签发时间，`jti` 是令牌唯一标识，用于日志与排障。远程校验返回的是 `/userinfo` 账号对象，过期与撤销由身份云判断，不保证带 `exp` / `jti`；两路都可信的只有 `sub`。

`iss` 与 `aud` 是签发方与受众。当前身份云签发的令牌可能为空或缺省；只有 resource server 配置了期望值时才强校验，这是兼容窗口，不是永久放宽。兼容窗口的结束条件是身份云稳定签发 `iss` / `aud`：一旦配置了 `AUTH_JWT_ISSUER` 或 `AUTH_JWT_AUDIENCE`，空值或不匹配都必须拒绝。这两个变量只在本地校验时由 verifier 读取；远程校验的 `iss` / `aud` 由身份云在签发令牌时保证，resource server 不另校验。

`roles` 与 `permissions` 是令牌自带的授权 claims（声明），下一节展开。

## 第五步 分清认证、授权与资源所有者

认证（authentication）回答「是谁」，授权（authorization）回答「能做什么」，resource owner（资源所有者）回答「这条资源归不归他」。三者不能混在一起。

`roles` 是平台或本域角色，粒度较粗，在令牌里是字符串数组，也兼容空格分隔的字符串。身份云当前只有 `admin` 一个角色有明确语义：判后台入口就看它，普通账号应当得到 403。非 `admin` 角色可以出现在 claims 里，但 toolkit 不替它们赋予平台语义。`roles` 不直接参与 `RequirePermission` 的默认判断；它用于平台/本域角色判断，或者由你的 checker 先把 subject 的角色映射成权限。服务里不要另维护一份管理员名单。

`permissions` 是显式权限动作，例如 `account:read`、`payment:write`。令牌里的 `permissions` 是显式权限；权限数据源（role-permission store）是 resource server 自己维护的角色→权限数据，两者不是同一份：middleware 先看令牌 `permissions`，空数组按没有处理，再查权限数据源。令牌 `permissions` 命中就直接放行；没命中才查权限数据源。两边都有也不合并，先命中的那一边为准。角色到权限的映射、权限数据的来源与维护都归 resource server；toolkit 只提供 `rbac.PermissionChecker` 接口和适合角色少、变化慢的内存实现。接口只有一个方法：`HasPermission(ctx, subject, permission) (bool, error)`；内存实现用 `rbac.NewMemoryChecker(userRoles, rolePerms)` 构造，两张表都是 `map[string][]string`：`userRoles` 是 subject → 角色，`rolePerms` 是角色 → 权限，返回 `*rbac.MemoryChecker`。本地校验用 `RequirePermission(checker, permission)` 串在 `RequireAuth` 之后；`HasPermission` 报错时 middleware 映射为 500 `permission lookup failed`。完整签名见 [API 参考](../api-references/go.md#pkgrbac)；`RequireAuth` 与 `RequirePermission` 的包路径与用法见[本地校验的中间件](local-verify.md#挂到-http-中间件)与 [API 参考的 middleware](../api-references/go.md#pkgmiddleware)。

toolkit 的权限 middleware 是给本地校验用的；远程校验路径没有现成 middleware，接入方在 handler 里拿到 `sub` 后直接调用 `PermissionChecker`。远程路径要自己用业务数据构造 checker（如 `NewMemoryChecker` 的 `userRoles`），toolkit 不提供角色数据。

资源所有者校验（ownership check）以 `sub` 为第一口径。资源记录里保存创建者或归属者的 `sub`，请求进来后用 `sub` 与之比较；`ownerID` 由接入方从自己的库里查出，toolkit 不读业务数据。toolkit 的 `owner.MatchSubject(subject, ownerID)` 两个参数都是字符串，返回布尔值，`subject` 传标准化后的 `sub`，不是整个 claims 对象。它会去掉两侧空白并要求非空相等，不返回错误，不要在业务侧再写一份。

默认 fail-closed：受保护资源（protected resource）没有明确通过规则时拒绝，不做「配置缺失就放行」。

## 第六步 用统一语义拒绝

身份或权限判断失败时，状态码要区分清楚。

- 没带令牌、令牌无效、过期或撤销，返回 401；
- 已认证但权限不足，返回 403；
- 权限数据源（role-permission store）或 checker 自身异常，返回 500，不能降级放行；
- 身份云不可达、超时、返回无法解析的内容，返回 502，也不能放行。

远程校验的包把对外错误码固定为 `authorization_required` / `token_revoked` / `token_expired`（401）与 `auth_upstream_unavailable`（502），响应体是两层 `{"error":{"code":"...","message":"..."}}`。本地校验的 middleware（中间件）用一层 `{"error":"..."}`，`unauthorized`（401）、`forbidden`（403）与 `permission lookup failed`（500）。远程的 `message` 是固定中文文案（例如「令牌已撤销，请重新创建」），`code` 只有四个固定值；判断逻辑只看 `code`，不要把 `message` 当枚举。本地一层体只有 `error` 字符串，没有 `code` 字段。500 只出现在本地 middleware 的 checker 报错，形状是一层 `{"error":"permission lookup failed"}`；远程四个对外码里没有 500。两套响应体分别由 `identity.WriteHTTPError` 与 `pkg/middleware` 写出，完整字段见 [API 参考的对外错误输出](../api-references/go.md#对外错误输出) 与 [middleware](../api-references/go.md#pkgmiddleware)。两套口径各自一致，选一套即可。如果同一服务同时接入两套，就在最外层统一包装，把另一种形状改写成同一种；toolkit 不提供统一包装函数，由接入方在最外层 middleware 或 handler 里自己改写，不要在 handler 里各写一套。

401 与 403 必须带 `WWW-Authenticate`（RFC 6750 §3）。没带令牌时只写 `Bearer`，不附错误信息，例如 `WWW-Authenticate: Bearer`；令牌无效、过期或撤销时写 `WWW-Authenticate: Bearer error="invalid_token", error_description="..."`；已认证但权限不足的 403 写 `WWW-Authenticate: Bearer error="insufficient_scope", error_description="..."`。头里的 `error_description` 只放 ASCII，中文文案留在响应体里，避免 OAuth client 解析失败。本地校验 middleware 的 403 同样带 `WWW-Authenticate: Bearer error="insufficient_scope"`；401 按情形带 `Bearer` 或 `Bearer error="invalid_token"`。500 不是认证挑战，不带 `WWW-Authenticate`。

远程校验里未知错误一律按上游故障处理，不得降级为放行。

## 第七步 准备密钥与配置

远程校验只需要知道身份云基址。`AUTH_API_BASE_URL` 填接入方的 API 网关基址，不要带 `/qtcloud-auth`：身份云在网关下的 `/qtcloud-auth`，由包自己拼接；默认网关是 `https://api.quanttide.com`，派生出的身份云基址是 `https://api.quanttide.com/qtcloud-auth`，远程校验请求的完整地址是 `.../qtcloud-auth/userinfo`。

本地校验还要准备公钥或密钥。RS256 的 access token 需要身份云公钥，来源三选一：`AUTH_JWT_PUBLIC_JWK` 填完整的 JWK 或 JWKS JSON（`{"keys":[...]}`）；`AUTH_JWT_PUBLIC_PEM` 填完整的 RSA 公钥 PEM，包含 `BEGIN` / `END` 两行；`AUTH_JWKS_URL` 填远程 JWKS 地址。身份云目前没有发布 JWKS 端点，所以远程 JWKS 现在没有可取的公钥，实际做法是向身份云维护者索取公钥 PEM，或从身份云部署配置导出，再人工注入环境变量或 KMS / secret manager，轮换时替换并重启进程（公钥在构造 verifier 时读入）。三个来源可以同时配置，验签时按 JWK、PEM、远程 JWKS 的顺序依次尝试，任一来源能验过就通过，全部失败才判无效；任一来源格式解析失败会在构造 verifier 时直接报错。构造 verifier 的函数与字段对应关系见 [API 参考的 `tokenverify.Config`](../api-references/go.md#config)。

HS256 的 service token 用 `SECRET_KEY`，签发方与校验方共享同一串密钥；用足够长的随机串（建议至少 32 字节），不要写进代码或日志。签发方用 `servicetoken.NewSigner(secret, issuer, audience)` 初始化再调用 `Sign`，这里的 `secret` 就是校验方 `SECRET_KEY` 的值；issuer/audience 由部署配置提供，签发与校验两侧共用同一组：`NewSigner(secret, issuer, audience string)` 返回 `*Signer`，`Sign(subject string, ttl time.Duration, options ...Option)` 返回 `(string, error)`，issuer 与 audience 可留空。留空时签出的令牌不带对应 claim，校验方也留空 `AUTH_JWT_ISSUER` / `AUTH_JWT_AUDIENCE` 就不比对；要限定本域，签发与校验两侧填同一组值。校验方构造 verifier 后调用 `Verify`，见 [API 参考的 tokenverify](../api-references/go.md#pkgtokenverify)。用法见[本地校验的服务间令牌](local-verify.md#签发服务间令牌)。生产环境至少要配置 `SECRET_KEY`；走本地校验时，还要配置一种身份云公钥来源。两者互不替代：`SECRET_KEY` 只给 service token，公钥只给 access token；服务可以两者都配，也可以只配其中一种，取决于它接收哪些令牌。

`AUTH_JWT_ISSUER` 与 `AUTH_JWT_AUDIENCE` 可选：留空就不校验 `iss` / `aud`；填了就按期望值强校验，令牌里的值为空或不匹配都拒绝。完整变量清单见[契约的最小配置面](../dev-guide/toolkit-contract.md#最小配置面)。

验签算法只接受明确支持的 RS256 与 HS256，拒绝 `none` 与未知算法。

## 第八步 再落到具体语言

概念到这里就齐了。确认只接 access token 的办法是看调用方：浏览器登录后拿到的是 JWT access token；脚本、连接器或智能体通常用 `qtpat_` PAT。最终以实际请求是否可能带 PAT 为准，拿不准就选远程校验。Go 的接入按主题分篇。先读[远程校验](remote-verify.md)：它是默认方式，最小配置是 `AUTH_API_BASE_URL`，入口是 `identity.New(...)` 后调用 `UserInfo`，里面的最小可编译文件用的就是远程校验。`UserInfo` 返回的 `User.Sub` 已经是标准化后的主体；错误语义与 `WriteHTTPError` 的映射由包完成，接入方只需用 `errors.Is` / `errors.As` 判断。远程校验覆盖 PAT，`UserInfo` 对 PAT 返回的 `User.Sub` 同样是标准化后的主体。只有确认只接 access token、并且手里已有公钥或共享密钥，再读[本地校验](local-verify.md)。

- [远程校验：userinfo](remote-verify.md) —— 默认方式，含一个可编译的最小文件
- [本地校验](local-verify.md) —— 自己校验 JWT，含中间件与服务间令牌
- [安装与版本](install.md) —— `go get`、版本与升级
- [Go API 参考](../api-references/go.md) —— 函数签名、结构体字段与错误码

目前只有 Go 有服务端接入包与指南；TypeScript 与 React 是客户端 SDK / 客户端库，接法以各自包的 README 为准，尚未写成服务端指南。
