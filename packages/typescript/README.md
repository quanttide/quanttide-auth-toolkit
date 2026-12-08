# quanttide-auth

量潮身份云客户端 TypeScript SDK：登录、token 存储、身份解析、账号信息。

覆盖身份云公开端点（`/oauth/token`、`/userinfo`、`/oauth/password/change`），把各前端重复手写的登录接入（auth lite、auth studio、qtclass studio 各抄过一份）收敛为一个包。运维端点（`/admin/*`）不经过客户端，不在本包范围。

## 安装

```bash
npm install quanttide-auth
```

## 使用

```ts
import { AuthClient } from "quanttide-auth";

const auth = new AuthClient({ baseUrl: "https://api.quanttide.com/qtcloud-auth" });

// 登录（502/503/504 冷启动自动唤醒重试，默认 3 次 × 3 秒）
await auth.login(username, password);

// 登录态
auth.hasToken();      // 是否已持有 token
auth.token();         // 本地 token
auth.userId();        // 解 JWT payload 取 sub
auth.logout();        // 清除本地 token

// 账号信息与修改（需已登录）
await auth.fetchUserInfo();               // sub/username/email/phone/nickname
await auth.updateNickname("张果");         // POST /userinfo（网关不支持 PATCH）
await auth.changePassword(old, next);      // POST /oauth/password/change
```

## 选项

| 选项 | 默认 | 说明 |
|------|------|------|
| `baseUrl` | 构建注入 `VITE_QTCLOUD_AUTH_BASE_URL`，缺省 `http://localhost:8080` | 身份云地址 |
| `storageKey` | `qtcloud_account_jwt` | token 本地存储键 |
| `storage` | `localStorage` | 存储实现，非浏览器环境传入同接口对象 |

## 失败语义

- 凭证错误等业务失败：`AuthError`，`status` 携带 HTTP 状态码，`message` 取服务端 `error_description`。
- 网关 502/503/504：共享 RDS Serverless 冷启动唤醒，`AuthError.waking` 为真，`login` 内部自动重试。

## 开发

```bash
npm install
npm run typecheck
npm test
npm run build
```
