# quanttide-auth

量潮身份云客户端 TypeScript SDK：登录、token 存储、身份解析、账号信息。

覆盖身份云公开端点（`/oauth/token`、`/userinfo`、`/oauth/password/change`），把各前端重复手写的登录接入（auth lite、auth studio、qtclass studio 各抄过一份）收敛为一个包。运维端点（`/admin/*`）不经过客户端，不在本包范围。

## 安装

```bash
npm install quanttide-auth
```

用国内镜像（npmmirror 等）时新版本会滞后同步，首次安装常见 `notarget`：加 `--registry=https://registry.npmjs.org` 直连官方仓库，或等镜像同步。

## 使用

```ts
import { AuthClient } from "quanttide-auth";

const auth = new AuthClient({ baseUrl: "https://api.quanttide.com/qtcloud-auth" });

// 登录（502/503/504 冷启动自动唤醒重试，默认 3 次 × 3 秒）
await auth.login(username, password);

// 唤醒重试用时长：onRetry 的 hint 是包生成的成品文案，直接展示即可
await auth.login(username, password, {
  onRetry: ({ hint }) => setHint(hint),
});
// 重试耗尽（err.waking）时的终态提示也用包的口径
import { WAKING_HINT } from "quanttide-auth";

// 注册（/oauth/register）：成功即写入 token 进登录态，失败文案已本地化
await auth.register(username, password);

// 长期访问令牌（给浏览器之外的客户端：连接器、Agent、CI）
const created = await auth.createToken({ name: 'workbuddy 连接器', expiresInDays: 365 })
created.token // qtpat_… 明文只在这里出现一次
await auth.listTokens()
await auth.revokeToken(created.id)

// 登录态
auth.hasToken();      // 是否已持有 token
auth.token();         // 本地 token
auth.userId();        // 解 JWT payload 取 sub
auth.logout();        // 清除本地 token

// 账号信息与修改（需已登录）
await auth.fetchUserInfo();               // sub/username/email/phone/nickname
await auth.updateNickname("小明");         // POST /userinfo（网关不支持 PATCH）
await auth.changePassword(old, next);      // POST /oauth/password/change
```

## 选项

| 选项 | 默认 | 说明 |
|------|------|------|
| `baseUrl` | 构建注入 `QTCLOUD_AUTH_BASE_URL`（不带 `VITE_` 前缀）；未注入时开发模式回 `http://localhost:8080`，正式构建回生产入口 | 身份云地址 |
| `storageKey` | `quanttide-auth-jwt` | token 本地存储键 |
| `storage` | `localStorage` | 存储实现，非浏览器环境传入同接口对象 |

## 失败语义

- 凭证错误等业务失败：`AuthError`，`status` 携带 HTTP 状态码。登录时 `/oauth/token` 返回 400 `invalid_grant`（旧版服务端为 401）统一提示 `CREDENTIAL_HINT`「账号或密码错误」——服务端返回的是英文 OAuth 原文，不回显到界面；其他端点的失败仍取服务端文案，依次读 `error_description`/`error`/`message`/`detail`，都无才降级为 `HTTP <status>`。
- 网关 502/503/504：共享 RDS Serverless 冷启动唤醒，`AuthError.waking` 为真，`login` 内部自动重试（可用 `onRetry` 拿进度）。
- 未持有 token 调账号接口：直接抛 401「未登录」，不发请求——页面判 401 回登录态即可，无需先 `hasToken()`。

## 开发

```bash
npm install
npm run typecheck
npm test
npm run build
```
