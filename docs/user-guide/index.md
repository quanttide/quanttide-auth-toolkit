# 用户指南

要把「这个请求是谁」对齐到身份云，先在下表选一种校验方式，再按语言读具体接法。

## 校验令牌：userinfo 校验还是本地验签

| 校验方式 | 用哪个包 | 什么时候用 | 现在谁在用 |
|------|----------|------------|------------|
| `GET /userinfo` | `pkg/identity` | 默认。access token 与 personal access token（PAT，`qtpat_`）通吃；PAT 没有签名可验，只有这一种校验方式可行 | qtclass、qtadmin、qtconsult、qtdata |
| 本地验签 | `pkg/tokenverify` + `pkg/jwks` | 手里有密钥或公钥、只接 access token、愿意少一次往返调用 | qtcloud-pay（HS256 服务间令牌） |

两种校验方式并列，不互相封装：不要把两种校验合并成一个统一接口。

## 按语言读

目前只有 Go 有接入指南；TypeScript 与 React 绑定包的接法以各自包的 README 为准，尚未写成指南。

- [Go 接入指南](go.md) —— 一个可编译的最小文件、装法、userinfo 校验五步、本地验签、单测、排错、现有实现对照
- [Go API 参考](../api-references/go.md) —— 函数签名、结构体字段、错误码与对外失败语义
