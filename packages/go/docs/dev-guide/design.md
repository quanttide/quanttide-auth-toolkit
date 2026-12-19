# 设计说明

## 地层库边界

toolkit 只承载跨各接入方重复的接入契约：token、claims、HTTP 语义、权限接口和服务凭据。各接入方自己的路由保护表、数据库模型、角色初始化和资源归属查询不进入 toolkit。

## 失败语义

认证失败与授权失败必须分开：

- 401：缺 token、签名错误、过期、claims 无法标准化。
- 403：已认证但本域权限或属主校验未通过。
- 500：权限存储或 checker 异常。

默认实现 fail-closed，避免配置缺失时误放行业务 API。

## 兼容窗口

`qtcloud-auth` 当前 access token 可能没有 `iss` / `aud`。第一版允许接入方不配置期望值；一旦配置，必须严格匹配。

## userinfo 校验与本地验签并存

身份云同时签发 access token 与 personal access token（PAT，`qtpat_`）。PAT 没有签名可验，本地验签覆盖不到，
而连接器与智能体持有的正是 PAT，所以接身份云默认用 userinfo 校验 `/userinfo`（`pkg/identity`）。

本地验签（`pkg/tokenverify` + `pkg/jwks`）只在两个条件同时成立时使用：只接 access token、且能拿到公钥。
身份云当前没有发布 `/jwks`，走本地验签就必须人工分发公钥 PEM——这本身与「集中封装」相反。

两种校验方式并列，**不合并成一个统一接口**：合并后的接口要么强制 userinfo 校验（少一次往返用不上），要么强制本地验签（PAT 验不了）。

## 不缓存

`pkg/identity` 不提供缓存开关。撤销要即时生效，缓存的收益是一次往返调用，代价是撤销后仍可用的一段窗口；
风险与收益不对称，所以不把开关留给使用方。

## JWKS 刷新与故障保活

远程 JWKS 默认按 TTL 刷新，拉取失败即本次验签失败（`NewCachedProvider` 原行为）。
`NewCachedProviderWithOptions` 可显式启用：未知 `kid` 触发刷新、最小刷新间隔与 singleflight、
拉取失败时继续使用已有缓存（stale-on-error）。默认关闭，避免未配置使用方的行为变化。

## 错误映射扩展

默认 `HTTPError` / `WriteHTTPError` 的四个对外码与挑战头固定不变。
`ErrorMapper` 只在默认映射之前叠加领域规则，让接入方的 403、租户缺失等错误不必各自写一份 switch，
同时保持 401/403 的 `WWW-Authenticate` 由包统一生成。
