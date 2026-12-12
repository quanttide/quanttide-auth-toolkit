# 排错

| 现象 | 原因 | 处理 |
|------|------|------|
| `go get` 报 `unknown revision` 或拉不到版本 | 代理缓存了建 tag 之前的 refs | `GOPROXY=direct` 拉，或等半小时；别当成 tag 打错 |
| `go` 报模块要求更高版本 | 本模块 `go 1.26.4`，而业务仓 `go` 指令更低时工具链不会自动升级 | 把业务仓 `go.mod` 的 `go` 指令提到 `1.26.4`（或加 `toolchain go1.26.4`） |
| 所有受保护请求 401 | `Authorization` 头没转发，或不是 Bearer 方案 | handler 里原样传 `r.Header.Get("Authorization")` |
| 401，但用户说刚登录 | PAT 被撤销或过期 | `errors.As` 取 `*identity.Error` 看 `Code`；这两类该提示重建令牌 |
| 502 集中在冷启动第一个请求 | 默认 5 秒超时不够首次 TLS 握手 | 注入 15 秒客户端（判据见[远程校验第二步](remote-verify.md)） |
| 持续 502 | 上游不可达、DNS、网关路径错 | 查 `AuthBaseURL` 的派生结果与网络；不要改成放行 |
| 本地验签一律 `ErrInvalidToken` | 公钥来源全空、`kid` 对不上，或 HS256 没配 `HMACSecret` | 对照[本地验签](local-verify.md)检查 `tokenverify.Config` |
| 客户端报「拿不到认证挑战」 | 401/403 少了 `WWW-Authenticate` | 自己渲染响应体时同步调 `identity.WWWAuthenticate` |
| 时有时无的 401 | 业务侧按状态码或字符串分支 | 改回 `errors.Is` |
