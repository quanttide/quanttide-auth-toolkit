# TypeScript API 参考

npm 包 `quanttide-auth`，当前版本 `0.1.0`。入口 `dist/index.js`，类型 `dist/index.d.ts`。覆盖身份云公开端点：登录、注册、token 存储、身份解析、账号信息、长期访问令牌。

```bash
npm install quanttide-auth
```

## 导出总览

常量：`WAKING_HINT`、`CREDENTIAL_HINT`、`DEFAULT_BASE_URL`。

类：`AuthError`、`AuthClient`。

类型：`UserInfo`、`LoginOptions`、`RetryInfo`、`PersonalToken`、`CreatedPersonalToken`、`CreateTokenOptions`、`AuthClientOptions`。

## 常量

| 符号 | 值或来源 | 说明 |
|------|----------|------|
| `WAKING_HINT` | `认证服务正在唤醒（首次访问约 1 分钟），请稍后重试` | 唤醒重试耗尽后的终态提示 |
| `CREDENTIAL_HINT` | `账号或密码错误` | `/oauth/token` 返回凭证失败（400 `invalid_grant`，兼容旧版 401）时的统一文案 |
| `DEFAULT_BASE_URL` | 构建注入 `QTCLOUD_AUTH_BASE_URL`；未注入时开发模式 `http://localhost:8080`、正式构建 `https://api.quanttide.com/qtcloud-auth` | 默认身份云地址 |

## AuthError

```ts
class AuthError extends Error {
  constructor(message: string, status?: number)
  readonly status?: number
  get waking(): boolean
}
```

`status` 是 HTTP 状态码；未发请求时为 `401`。`waking` 在 `502` / `503` / `504` 时为 `true`，表示网关冷启动唤醒。

## 类型

```ts
interface UserInfo {
  sub: string
  username: string
  email: string
  phone: string
  nickname: string
}

interface LoginOptions {
  retries?: number
  retryDelayMs?: number
  onRetry?: (info: RetryInfo) => void
}

interface RetryInfo {
  attempt: number
  retries: number
  delayMs: number
  hint: string
}

interface PersonalToken {
  id: string
  name: string
  prefix: string
  createdAt: string
  expiresAt?: string
  revokedAt?: string
  lastUsedAt?: string
}

interface CreatedPersonalToken {
  id: string
  name: string
  prefix: string
  token: string
  createdAt: string
  expiresAt?: string
}

interface CreateTokenOptions {
  name?: string
  expiresInDays?: number
}

interface AuthClientOptions {
  baseUrl?: string
  storageKey?: string
  storage?: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>
}
```

| 类型 | 字段说明 |
|------|----------|
| `LoginOptions` | `retries` 默认 3，含首次；`retryDelayMs` 默认 3000；`onRetry` 在每次唤醒重试前调用 |
| `RetryInfo` | `attempt` 是即将进行的第几次尝试，`hint` 是包生成的成品文案 |
| `CreateTokenOptions` | `name` 不填时发送空字符串，由服务端命名；`expiresInDays` 为 0 或不填表示不过期 |
| `AuthClientOptions` | `baseUrl` 默认 `DEFAULT_BASE_URL`；`storageKey` 默认 `quanttide-auth-jwt`；`storage` 默认 `localStorage` |

## AuthClient

```ts
class AuthClient {
  constructor(options?: AuthClientOptions)
}
```

构造时去掉 `baseUrl` 尾部 `/`。未传入 `storage` 时使用 `localStorage`；非浏览器环境必须传入同接口对象，否则构造时抛错。

| 方法 | 签名 | 说明 |
|------|------|------|
| `token` | `(): string \| null` | 当前本地 token，未登录为 `null` |
| `hasToken` | `(): boolean` | 是否已持有 token |
| `userId` | `(): string \| null` | 解 JWT payload 取 `sub`，兼容 `user_id` / `userId`；不验签 |
| `login` | `(username, password, options?): Promise<string>` | 账号密码登录，返回并存储 access token |
| `register` | `(username, password): Promise<string>` | 注册并直接进入登录态 |
| `logout` | `(): void` | 清除本地 token |
| `fetchUserInfo` | `(): Promise<UserInfo>` | 拉取当前账号信息 |
| `updateNickname` | `(nickname: string): Promise<void>` | 改昵称，用 `POST /userinfo` |
| `changePassword` | `(oldPassword, newPassword): Promise<void>` | 改密码 |
| `createToken` | `(options?): Promise<CreatedPersonalToken>` | 创建长期访问令牌 |
| `listTokens` | `(): Promise<PersonalToken[]>` | 列出本人令牌，含已撤销 |
| `revokeToken` | `(id: string): Promise<void>` | 撤销令牌，即时生效 |

### 方法行为

`login` 发 `POST /oauth/token`，表单 `grant_type=password` + `username` / `password`。成功写入并返回 `access_token`。凭证失败（400 `invalid_grant`，兼容旧版 401）一律抛 `AuthError(CREDENTIAL_HINT, status)`；其他失败取服务端文案。只有 `AuthError.waking`（502/503/504）才重试，默认最多 3 次、间隔 3000 ms；每次重试前调用 `options.onRetry`。

`register` 发 `POST /oauth/register`，JSON `username` / `password`。用户名 3—64 位、密码至少 6 位。成功写入并返回 `access_token`，注册即进登录态。常见失败（用户名被占用、用户名长度、密码长度、邮箱/手机号已注册）由包本地化；响应缺少 `access_token` 时抛 `AuthError`。

`fetchUserInfo` 发 `GET /userinfo`，带 `Authorization: Bearer <token>`。未持有 token 时直接抛 `AuthError('未登录', 401)`，不发请求。非 2xx 抛 `AuthError('获取账号信息失败（HTTP <status>）', status)`。响应缺字段时补空字符串。

`updateNickname` 发 `POST /userinfo`，JSON `nickname`。用 POST 而不是 PATCH，因为传统版 API 网关不支持 PATCH。

`changePassword` 发 `POST /oauth/password/change`，JSON `old_password` / `new_password`。

`createToken` 发 `POST /tokens`，JSON `name` / `expires_in_days`。返回的 `token` 明文只出现一次，之后只能看到 `prefix`。响应缺少 `token` 时抛 `AuthError`。

`listTokens` 发 `GET /tokens`，把服务端的 `created_at` / `expires_at` / `revoked_at` / `last_used_at` 映射为 camelCase。

`revokeToken` 发 `DELETE /tokens/{id}`。`id` 为空时直接抛 `AuthError`；重复撤销按成功处理。

`userId` 只解码 JWT payload，不校验签名；需要可信身份时应调用身份云 `/userinfo` 或使用服务端校验。

## 端点

| 方法 | 端点 | 说明 |
|------|------|------|
| `login` | `POST /oauth/token` | 表单 `grant_type=password` |
| `register` | `POST /oauth/register` | JSON `username` / `password` |
| `fetchUserInfo` | `GET /userinfo` | Bearer 取账号信息 |
| `updateNickname` | `POST /userinfo` | JSON `nickname` |
| `changePassword` | `POST /oauth/password/change` | JSON `old_password` / `new_password` |
| `createToken` | `POST /tokens` | JSON `name` / `expires_in_days` |
| `listTokens` | `GET /tokens` | 列出本人令牌 |
| `revokeToken` | `DELETE /tokens/{id}` | 撤销本人令牌 |

## 失败语义

失败统一抛 `AuthError`，`status` 带 HTTP 状态码。未持有 token 调账号接口时直接抛 401「未登录」，不发请求。

登录凭证失败（400 `invalid_grant`，兼容旧版 401）一律用 `CREDENTIAL_HINT`；其他端点的服务端错误按顺序读取响应体 `error_description`、`error`、`message`、`detail`，都取不到才降级为 `HTTP <status>`。

网关 502/503/504 视为共享 RDS Serverless 冷启动唤醒：`AuthError.waking` 为真；只有 `login` 内部自动重试，其他方法不重试。

注册失败文案由包本地化，常见映射包括「这个用户名已被占用，换一个」「用户名要 3—64 个字符」「密码至少 6 位」「这个邮箱已注册过」「这个手机号已注册过」。

## 版本与发布

npm 版本不带 `v` 前缀；发布 tag 为 `typescript/vX.Y.Z`。当前 `0.1.0`。升版前读 `packages/typescript/CHANGELOG.md` 的「破坏点」与「迁移动作」。
