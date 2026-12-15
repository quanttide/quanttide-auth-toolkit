# 安装与版本

模块路径 `github.com/quanttide/quanttide-auth-toolkit/packages/go`，要求 `go 1.26.4`：业务仓 `go.mod` 的 `go` 指令也要不低于它，低于时不会自动升 toolchain，直接报 `requires go >= 1.26.4`。

## 安装

新服务照抄这个版本：

```bash
go get github.com/quanttide/quanttide-auth-toolkit/packages/go@v0.1.1-beta.1
```

`go.mod` 里落成（`require` 与 `go get` 的版本号都不带 `v` 前缀）：

```
require github.com/quanttide/quanttide-auth-toolkit/packages/go v0.1.1-beta.1
```

## 版本带上什么

- `v0.1.1-alpha.1` 起：`identity.HTTPError` / `WriteHTTPError`，四类语义的对外映射，不用自己写 switch。
- `v0.1.1-alpha.2` 起：`identity.AuthBaseURL` 从网关基址派生身份云基址；`WriteHTTPError` 与中间件补 `WWW-Authenticate`。
- `v0.1.1-beta.1` 起：收口 alpha 线，API 与行为同 `v0.1.1-alpha.2`，无新增变更。
- `v0.1.0` 及更早：只有四类错误语义（`Err*`），状态码、响应体、响应头全得自己定。

当前在 beta 线上，破坏性变更允许，但会在 CHANGELOG 里写明破坏点与迁移动作，升版前读那两节。现有各仓还都停在这之前，等于手上的包里没有上面这些函数，映射与基址派生仍各自写着。

字段与函数签名的完整清单见 [Go API 参考](../api-references/go.md)。

## 发布与升级

- 新版本发布用人类 tag `go/vX.Y.Z`；CI 跑 build / vet / test 后自动建 `packages/go/vX.Y.Z` 模块别名 tag；
- 预发布（`-alpha.N` / `-beta.N`）同样走这条线：人类 tag 与别名 tag 都推，`go get` 能直接拉到，不需要等正式版；
- 新代码一律先进预发布，正式版只收口（不装新代码）；
- alpha/beta 阶段允许破坏性变更，升级前读 CHANGELOG 的「破坏点」与「迁移动作」两节；
- 失败语义、端点、存储约定变更会在同一次提交内同步 `docs/dev-guide/concepts.md`，两者不一致时以概念文档为准。
