# 量潮身份认证标准库

身份云（authorization server，`qtcloud-auth`）与各 resource server 之间的接入契约库。它不签发用户令牌、不存账号，只把每个 resource server 都要重写一遍的接入动作收成包：令牌校验、身份字段、权限与属主判断、服务间凭据。

## 内容

### 用户指南

- [用户指南](user-guide/index.md) —— 已接入的库怎么接、接进来之后失败怎么对外说
- [Go 接入指南](user-guide/go.md) —— `packages/go` 的完整接入方式：配置、userinfo 校验、失败映射（包里已定，不用自己写）、单测

### API 参考

- [Go API 参考](api-references/go.md) —— `packages/go` 各包的函数签名、结构体字段、错误码与对外失败语义

### 开发指南

- [身份云接入需求](dev-guide/requirements.md) —— 为什么需要这套契约、各接入方当前手工接入的问题
- [身份云 API 与领域模型规格](dev-guide/specification.md) —— 端点组织原则、账号与令牌模型
- [toolkit 契约](dev-guide/toolkit-contract.md) —— 双方角色、Go 与 TypeScript 包的对外契约
