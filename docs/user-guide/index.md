# 用户指南

接入前先读[概念](../dev-guide/concepts.md)。那里定义了角色、令牌、claims、校验方式、权限、失败语义与配置；本页只讲 resource server 接入时的判断顺序和需要落地的动作。

## 第一步 确认请求带的是哪种令牌

看 `Authorization: Bearer <token>`。以 `qtpat_` 开头的是 PAT，只能远程校验；其余是 JWT，看 header 的 `alg`：RS256 是身份云 access token，HS256 是本域 service token。

access token 可以用身份云公钥本地校验，也可以发给 `/userinfo` 远程校验。service token 由本域用 `SECRET_KEY` 本地校验，不走 `/userinfo`。PAT 没有签名，本地验不了。

## 第二步 选校验方式

默认远程校验：把令牌发给身份云 `/userinfo`，覆盖 access token 与 PAT，撤销即时生效，代价是每个受保护请求多一次往返。请求是 `GET`，头是 `Authorization: Bearer <token>`；成功返回账号对象，`sub` 在顶层。

只有确认只接 access token、并且手里已有身份云公钥时，才用本地校验。本地校验不覆盖 PAT，也看不到撤销。service token 单独用 `SECRET_KEY` 本地验 HS256。

判据只有一句：请求上可能出现 `qtpat_`，就选远程校验。两种方式并列，不合并成一个统一接口。实际判断看路由的调用方：浏览器登录后走 access token；脚本、连接器、智能体通常用 PAT。拿不准就按可能带 PAT 处理。

## 第三步 读主体与 claims

本地校验返回 JWT claims，远程校验返回 `/userinfo` 账号对象。两路都可信的主体是 `sub`。本地 claims 兼容 `user_id` / `customer_id`，按 `sub` → `user_id` → `customer_id` 取第一个非空值；远程的 `User.Sub` 已经由包标准化。

本地校验要自己校验 `exp`，按当前时间精确比较，没有额外容差；缺失或过期都拒绝。远程校验的过期与撤销由身份云判断。`iss` / `aud` 只在本地校验、且配置了期望值时才强校验，期望值来自 `AUTH_JWT_ISSUER` / `AUTH_JWT_AUDIENCE`，空值或不匹配都拒绝；远程 `/userinfo` 不返回这两个 claim，由身份云负责。

字段语义、兼容顺序与兼容窗口见[概念的 Claims](../dev-guide/concepts.md#claims)。

## 第四步 判权限与资源所有者

认证之后才谈授权。`roles` 里当前只有 `admin` 有平台语义，但 toolkit 不自动给 `admin` 放行；后台入口是否放行由业务按角色判断，`RequirePermission` 仍只看 `permissions` 与权限数据源。

`permissions` 只在本地校验的 claims 里；远程 `/userinfo` 返回的是 `Role`，没有 `permissions`。本地 middleware 先看令牌 `permissions`，命中放行；空数组或没命中再查权限数据源，返回 false 就 403，返回 error 就 500。权限数据源就是接入方自己的角色→权限表或数据库；toolkit 只提供 `PermissionChecker` 接口，接入方实现它或使用内存实现。权限名按字面相等匹配，`*:*` 表示全部权限；命名空间、大小写与命名规则由接入方自己定。

资源所有者校验用 `sub` 与资源记录上的归属者字段比较；字段名可以是 `sub`、`owner_id` 或业务自己的叫法，值应是 `sub`；`ownerID` 就是接入方在 handler 里从自己的库查出资源记录后读出的值，再传给 `MatchSubject`，toolkit 不读业务数据。受保护路由要显式挂上认证与权限 middleware；没挂或没有明确通过规则，就是拒绝。默认 fail-closed。

角色、权限数据源与所有者校验的边界见[概念的权限与资源所有者](../dev-guide/concepts.md#权限与资源所有者)。

## 第五步 统一拒绝

401 用于没带令牌、令牌无效、过期或撤销；403 用于已认证但权限不足；500 用于权限数据源或 checker 异常；502 用于身份云不可达或返回无法解析。401 与 403 带 `WWW-Authenticate`，500 与 502 不带。例如无效令牌写 `WWW-Authenticate: Bearer error="invalid_token"`，权限不足写 `WWW-Authenticate: Bearer error="insufficient_scope"`。

远程校验与本地校验的对外码和响应体形状不同：远程是两层 `{"error":{"code":"...","message":"..."}}`，本地 middleware 是一层 `{"error":"..."}`。同一服务选一套，混用时在最外层统一改写，不要降级放行。远程：`authorization_required` / `token_revoked` / `token_expired` 对应 401，`auth_upstream_unavailable` 对应 502。本地：`unauthorized` 对应 401，`forbidden` 对应 403，`permission lookup failed` 对应 500。判断只用 `code`，不要比 `message`。

完整状态码、错误码与挑战头见[概念的失败语义](../dev-guide/concepts.md#失败语义)。

## 第六步 准备配置

远程校验只需要 `AUTH_API_BASE_URL`，填 API 网关基址，不带 `/qtcloud-auth`；默认网关是 `https://api.quanttide.com`，完整远程校验地址是 `https://api.quanttide.com/qtcloud-auth/userinfo`。

本地校验还要一种身份云公钥来源：`AUTH_JWT_PUBLIC_JWK`、`AUTH_JWT_PUBLIC_PEM` 或 `AUTH_JWKS_URL`。三个来源可以同时配置，按 JWK、PEM、远程 JWKS 顺序尝试，任一验过即通过。远程 JWKS 默认缓存 5 分钟；拉取失败时本次验签失败，不会用旧缓存放行。service token 用 `SECRET_KEY`。`AUTH_JWT_ISSUER` / `AUTH_JWT_AUDIENCE` 可选，配置后强校验。

`SECRET_KEY` 只给 service token，身份云公钥只给 access token，两者互不替代。生产至少配置 `SECRET_KEY`；走本地校验时再配置一种公钥来源。完整变量说明见[概念的配置面](../dev-guide/concepts.md#配置面)。

## 第七步 进入 Go 实现

- [远程校验：userinfo](remote-verify.md) —— 默认方式，含一个可编译的最小文件
- [本地校验](local-verify.md) —— 自己校验 JWT，含中间件与服务间令牌
- [安装与版本](install.md) —— `go get`、版本与升级
- [Go API 参考](../api-references/go.md) —— 函数签名、结构体字段与错误码

TypeScript 与 React 是客户端 SDK / 客户端库，接法以各自包的 README 为准；服务端目前只有 Go。
