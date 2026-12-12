# 量潮身份认证标准库

身份云（authorization server，`qtcloud-auth`）与各 resource server 之间的接入契约库。它不签发用户令牌、不存账号，只把每个 resource server 都要重写一遍的接入动作收成包：令牌校验、身份字段、权限与属主判断、服务间凭据。

## 内容

### 用户指南

- [用户指南](user-guide/index.md) —— 按请求生命周期解释角色、凭据、校验方式、claims、权限与失败语义，再进入 Go 分篇

### API 参考

- [Go API 参考](api-references/go.md) —— `packages/go` 各包的函数签名、结构体字段、错误码与对外失败语义
- [TypeScript API 参考](api-references/typescript.md) —— `quanttide-auth` 的类、方法、类型与失败语义
- [React API 参考](api-references/react.md) —— `react-quanttide-auth` 的 Provider、useAuth 与登录态约定

### 开发指南

- [概念](dev-guide/concepts.md) —— 角色、令牌、claims、校验方式、权限、失败语义与配置
