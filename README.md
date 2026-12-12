# quanttide-auth-toolkit

量潮身份认证标准库是身份云（authorization server）与各 resource server 之间的接入契约库。它不是认证服务本身，而是把登录后 token 验签、身份注入、权限判断、属主校验和服务间凭据这些重复接入工作标准化。

## 范围

- `docs/`：文档站源文件。
- `packages/go/`：Go 实现。
- `packages/typescript/`：TypeScript 客户端 SDK。
- `packages/react/`：React 绑定。

各 scope 的接入方式、接口与发布说明，以文档站和该 scope 内的说明为准。

## 文档

文档站：<https://quanttide.github.io/quanttide-auth-toolkit/>

## 许可

[Apache License 2.0](LICENSE)
