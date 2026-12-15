# React API 参考

npm 包 `react-quanttide-auth`，当前版本 `0.1.0`。依赖语言核心包 `quanttide-auth`，peer dependency `react >= 18`。只做 React 登录态同步；账号体系、端点、失败语义与 token 存储都在 `quanttide-auth`。

```bash
npm install react-quanttide-auth quanttide-auth react
```

## 导出总览

组件：`AuthProvider`。

Hook：`useAuth`。

从 `quanttide-auth` 重新导出：`AuthError`、`WAKING_HINT`、`CREDENTIAL_HINT`、`DEFAULT_BASE_URL`。

类型：`AuthState`、`AuthProviderProps`，以及重新导出的 `UserInfo`、`LoginOptions`、`RetryInfo`、`AuthClientOptions`。

## AuthProvider

```tsx
interface AuthProviderProps {
  children: ReactNode
  client?: AuthClient
}

function AuthProvider(props: AuthProviderProps): JSX.Element
```

`client` 可注入自定义 `AuthClient`，用于测试注入内存存储，或在同一应用里并存多套账号体系；缺省时创建 `new AuthClient()`。

必须在应用最外层包一次：

```tsx
<AuthProvider>
  <App />
</AuthProvider>
```

## AuthState

`useAuth()` 返回：

```ts
interface AuthState {
  token: string | null
  info: UserInfo | null
  infoError: string | null
  login: (username: string, password: string, options?: LoginOptions) => Promise<void>
  register: (username: string, password: string) => Promise<void>
  logout: () => void
  reload: () => Promise<void>
}
```

| 字段 | 说明 |
|------|------|
| `token` | 当前 token，未登录为 `null` |
| `info` | 账号信息 `sub` / `username` / `email` / `phone` / `nickname` |
| `infoError` | 账号信息加载失败（非 401），保留登录态，可 `reload()` 重试 |
| `login` | 登录成功后进入登录态并拉账号信息；失败抛 `AuthError` |
| `register` | 注册成功后进入登录态并拉账号信息；失败抛 `AuthError`，文案已本地化 |
| `logout` | 清除本地 token、账号信息与 `infoError` |
| `reload` | 重新拉账号信息；未登录时不做任何事 |

## useAuth

```ts
function useAuth(): AuthState
```

必须在 `AuthProvider` 内使用；不在 Provider 内调用会直接抛 `Error('useAuth 必须在 AuthProvider 内使用')`。

## 行为约定

装载时若有 token，立即调用 `/userinfo` 拉账号信息。成功写入 `info` 并清空 `infoError`。

`/userinfo` 返回 401 视为 token 失效：清本地 token、`token` 置 `null`、`info` 置 `null`，退回未登录态。页面按 `token === null` 展示未登录即可。

`/userinfo` 返回其他错误（如网关 5xx）时保留登录态，只把 `infoError` 置为「加载账号信息失败，请稍后重试」；调用 `reload()` 可重试。

`login` 调用 `AuthClient.login`，成功后把 `token` 同步到 React 状态；失败抛 `AuthError`，由调用方决定怎么显示。`options.onRetry` 可拿到唤醒重试进度 `RetryInfo`。

`register` 调用 `AuthClient.register`，成功后同步 `token`；失败抛 `AuthError`。

`logout` 调用 `AuthClient.logout`，并清空 `token`、`info` 与 `infoError`。

## 用法

```tsx
import { AuthProvider, useAuth } from 'react-quanttide-auth'

function App() {
  return (
    <AuthProvider>
      <Mine />
    </AuthProvider>
  )
}

function Mine() {
  const { token, info, infoError, login, logout, reload } = useAuth()

  if (!token) {
    return <button onClick={() => void login(username, password)}>登录</button>
  }
  if (infoError) {
    return <button onClick={() => void reload()}>重试</button>
  }
  return (
    <div>
      <p>{info?.nickname}</p>
      <button onClick={logout}>退出</button>
    </div>
  )
}
```

## 重新导出的符号

| 符号 | 来源 | 说明 |
|------|------|------|
| `AuthError` | `quanttide-auth` | 失败异常，带 `status` 与 `waking` |
| `WAKING_HINT` | `quanttide-auth` | 唤醒重试耗尽后的终态提示 |
| `CREDENTIAL_HINT` | `quanttide-auth` | 登录凭证失败（400 `invalid_grant`，兼容旧版 401）的统一文案 |
| `DEFAULT_BASE_URL` | `quanttide-auth` | 默认身份云地址 |
| `UserInfo` | `quanttide-auth` | 账号信息 |
| `LoginOptions` | `quanttide-auth` | 登录重试选项 |
| `RetryInfo` | `quanttide-auth` | 唤醒重试进度 |
| `AuthClientOptions` | `quanttide-auth` | 客户端构造选项 |

## 版本与发布

npm 版本不带 `v` 前缀；发布 tag 为 `react/vX.Y.Z`。当前 `0.1.0`。依赖的 `quanttide-auth` 版本随语言核心包升级同改；升版前读 `packages/react/CHANGELOG.md` 的「破坏点」与「迁移动作」。
