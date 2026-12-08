# Changelog

## [0.1.0-alpha.1] - 2026-12-08

- 初始化 TypeScript 客户端接入包（npm 包 `quanttide-auth`）：`AuthClient` 登录（含唤醒重试 3×3s）、token 本地存储（默认 localStorage，可注入）、JWT 身份解析（sub，兼容 user_id/userId）、账号信息与改昵称/改密码。
- 母本为 auth lite `authService.ts` 与 `accountApi.ts`，契约见 docs/toolkit-contract.md「客户端接入」节。
