# 用户指南

要把「这个请求是谁」对齐到身份云，先在下表选一种校验方式，再按主题读具体接法。这个库把每个接入方都要重写一遍的身份校验收进包：请求进来，一次校验，拿到 `sub` 和 `role`，业务侧只做身份校验、权限校验、错误映射。

## 远程校验还是本地验签

| 校验方式 | 用哪个包 | 什么时候用 | 现在谁在用 |
|------|----------|------------|------------|
| 远程校验：`GET /userinfo` | `pkg/identity` | 默认。access token 与 personal access token（PAT，`qtpat_`）通吃；PAT 没有签名可验，只有这一种校验方式可行 | qtclass、qtadmin、qtconsult、qtdata |
| 本地验签 | `pkg/tokenverify` + `pkg/jwks` | 手里有密钥或公钥、只接 access token、愿意少一次往返调用 | qtcloud-pay（HS256 服务间令牌） |

判据一句话：请求上可能带 `qtpat_` 开头的 PAT，就必须走远程校验——那是不透明串，本地没有签可验；确认只接 access token，才够条件走本地验签。

两种校验方式并列，不互相封装：不要把两种校验合并成一个统一接口。

## 按语言读

目前只有 Go 有接入指南；TypeScript 与 React 绑定包的接法以各自包的 README 为准，尚未写成指南。

Go 指南按主题分成多篇：

- [远程校验：userinfo](remote-verify.md) —— 默认方式，含一个可编译的最小文件；把令牌发给身份云
- [本地验签](local-verify.md) —— 用密钥或公钥自己验 JWT，含中间件与服务间凭据
- [安装与版本](install.md) —— `go get`、版本带上什么、发布与升级
- [Go API 参考](../api-references/go.md) —— 函数签名、结构体字段、错误码与对外失败语义
