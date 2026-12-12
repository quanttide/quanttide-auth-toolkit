# CONTRIBUTING.md - 贡献指南

本仓库是量潮身份云的标准库：把各前端重复手写的登录接入、验签、身份注入、权限判断收敛为可复用的包。贡献任何代码前，先确认它属于「包」还是「使用方」。

## 设计准则：尽可能集中封装

**尽可能集中封装，减少整个系统的复用成本，提高系统表现一致性。**

一件事只要需要两个以上使用方保持一致——同一重试策略、同一句用户可见文案、同一失败语义、同一存储约定——就归包；使用方只做展示与编排。只有一个使用方需要的界面结构、页面跳转、样式，留在使用方，不要进包。

代价对比很清楚：同一条口径留在三个前端各写一遍，改一次口径要改三处，且三处必然在某次迭代里分叉；收进包以后只改一处、发一个版本。

核心包不允许依赖 UI 框架。React/Vue/Flutter 的胶水（hook、组件、页面）留在各站，重复到第三份再评估收进包。

## 仓库结构

| 路径 | 说明 |
|------|------|
| `docs/user-guide/` | 用户接入指南 |
| `docs/dev-guide/` | 接入需求、端点规格、provider/client 契约（`toolkit-contract.md` 为对外契约） |
| `packages/go/` | Go 实现：验签、JWKS、中间件、RBAC、属主校验、服务间凭据 |
| `packages/typescript/` | TypeScript 客户端接入包（npm 包 `quanttide-auth`） |
| `packages/react/` | React 绑定（npm 包 `react-quanttide-auth`），依赖 `packages/typescript` |

## 开发与验证

```bash
# TypeScript 包
cd packages/typescript
npm ci
npm run typecheck
npm test
npm run build

# Go 包
cd packages/go
go test ./...
```

改动提交前以上命令必须全绿；契约文档 `docs/dev-guide/toolkit-contract.md` 同一次提交内同步。

## 发布

发布由 tag 触发，不手动运行工作流：

| 语言 | tag 形式 | 说明 |
|------|----------|------|
| Go | `go/vX.Y.Z` | module 路径带子目录前缀 |
| TypeScript | `typescript/vX.Y.Z` | npm 版本号无 `v` 前缀；工作流校验 tag ↔ `package.json` ↔ CHANGELOG |
| React 绑定 | `react/vX.Y.Z` | 同上；依赖的 `quanttide-auth` 版本随语言核心包同改 |

TypeScript 发布流程：改 `packages/typescript/package.json` 版本与 `CHANGELOG.md` → 提交推送 → 打 tag 推送 → 工作流跑质量门、`npm publish`、并轮询 npm tarball 到可用为止。

使用方升级须知：国内镜像（npmmirror 等）同步滞后，安装新版本若报 `notarget`，加 `--registry=https://registry.npmjs.org` 直连官方仓库或等镜像同步。

## 版本与兼容

版本号由维护者决定。alpha/beta 阶段允许破坏性变更，但必须在 CHANGELOG 与提交信息中写明破坏点和迁移动作；使用方的依赖范围形如 `^0.1.0-alpha.3`，在 npm 语义下只匹配 `0.1.0-*`，跨到 `0.1.1` 需使用方手改。
