# AGENTS.md - Agent 工作指南

本文件定义 AI 在本仓库（quanttide-auth-toolkit）中工作时的约束。核心只有一条设计准则，其余是流程。

## 设计准则：尽可能集中封装

**尽可能集中封装，减少整个系统的复用成本，提高系统表现一致性。**

判断标准很简单——同一件事是否需要两个以上使用方保持一致：

| 情况 | 归属 |
|------|------|
| 两个以上使用方需要同一策略、同一句话、同一失败语义、同一存储约定 | **归包**，使用方只做展示与编排 |
| 只有一个使用方需要的界面结构、页面跳转、CSS | 留在使用方，不进包 |
| 包的核心逻辑依赖某个 UI 框架 | 不允许——核心保持零框架依赖 |

出现**第二个**使用方时就要判断是否属于「系统级」，不再等第三个。把系统级行为留在使用方各写一遍，成本会随使用方数量线性增长，且口径必然分叉。

已归包的实例（新增系统级能力时照此类推）：

- 唤醒重试策略（502/503/504 × 3 次 × 3 秒）与重试进度提示 `RetryInfo.hint`
- 冷启动终态文案 `WAKING_HINT`
- 失败语义：401 不重试、未持 token 抛 401「未登录」、服务端错误字段宽容读取（`error_description`/`error`/`message`/`detail`）
- token 存储键 `quanttide-auth-jwt`、baseUrl 的 `VITE_QTCLOUD_AUTH_BASE_URL` 注入约定
- 注册（`/oauth/register`）与注册失败的本地化口径
- 长期访问令牌（`/tokens` 的创建/列出/撤销）
- 登录态在 React 侧的同步（Provider/`useAuth`、401 自动退登录态）——单独成包 `react-quanttide-auth`，依赖语言核心包

## 流程约束

1. **版本号由用户决定**，不得自行决定或擅自发布；预发布也须推送到包仓对应 tag。
2. **发布只由 tag 触发**：Go 用 `go/vX.Y.Z`，TypeScript 核心包用 `typescript/vX.Y.Z`，React 绑定包用 `react/vX.Y.Z`；npm 版本号无 `v` 前缀（校验时剥到 `typescript/v` 为止）。工作流不得加 `workflow_dispatch`。
3. **改行为必须同步契约**：`docs/dev-guide/toolkit-contract.md` 是对外契约，行为变更（端点、失败语义、存储约定）必须同一次提交内更新。
4. **改包必须跑绿**：TypeScript 侧 `npm ci && npm run typecheck && npm test && npm run build`；Go 侧 `go test ./...`。
5. **破坏性变更要标注**：提交信息与 CHANGELOG 明确写出破坏点（alpha/beta 阶段允许破坏，但必须写清迁移动作）。

## 提交

修改完成后直接提交并推送到远端，无需另行请示，除非用户明确说「只提交不推」。涉及其他仓库（使用方）的推送需先获得同意。
