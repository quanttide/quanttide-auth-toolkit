# 量潮身份认证标准库

身份云 provider（`qtcloud-auth`）与各业务云 client provider 之间的接入契约库。它不发 token、不存账号，只把每个业务云都要重写一遍的接入动作收成包：token 回查与验签、身份字段、权限与属主判断、服务间凭据。

## 内容

- [用户指南](user-guide/index.md) —— 已接入的库怎么接、接进来之后失败怎么对外说
- [Go 接入指南](user-guide/go.md) —— `packages/go` 的完整接入方式：配置、回查、失败映射（包里已定，不用自己写）、单测
- [身份云接入需求](requirements.md) —— 为什么需要这套契约、各业务云当前手工接入的问题
- [身份云 API 与领域模型规格](specification.md) —— 端点组织原则、账号与令牌模型
- [toolkit 契约](toolkit-contract.md) —— 双方角色、Go 与 TypeScript 包的对外契约
