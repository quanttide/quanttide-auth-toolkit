# react-quanttide-auth

量潮身份云的 React 绑定：把登录态收成全站唯一来源。依赖语言核心包 [`quanttide-auth`](../typescript)。

分层约定：语言核心包管账号体系、端点、失败语义、token 存储；框架绑定包只管 React 状态同步。Go、Flutter 侧不装本包。

## 安装

```bash
npm install react-quanttide-auth quanttide-auth react
```

## 使用

```tsx
import { AuthProvider, useAuth } from "react-quanttide-auth";

// 应用最外层包一次
<AuthProvider>
  <App />
</AuthProvider>;

// 页面里取登录态
function Mine() {
  const { token, info, infoError, login, logout, reload } = useAuth();

  if (!token) {
    return <button onClick={() => void login(username, password)}>登录</button>;
  }
  if (infoError) {
    return <button onClick={() => void reload()}>重试</button>;
  }
  return <p>{info?.nickname}</p>;
}
```

## 状态

| 字段 | 含义 |
|------|------|
| `token` | 当前 token（本地存储），未登录为 `null` |
| `info` | 账号信息 `sub`/`username`/`email`/`phone`/`nickname` |
| `infoError` | 账号信息加载失败（非 401，如网关 5xx）：保留登录态，可 `reload()` 重试 |
| `login(username, password, options?)` | 登录；失败抛 `AuthError` 由调用方显示。`options.onRetry` 可拿唤醒重试进度 |
| `register(username, password)` | 注册（用户名 3—64 位、密码至少 6 位）：成功即进登录态，失败文案已本地化 |
| `logout()` | 清本地 token 与账号信息 |
| `reload()` | 重新拉账号信息 |

行为约定：装载时若有 token 就拉账号信息；`/userinfo` 返回 401 视为 token 失效，自动清 token 退回未登录态；网关 5xx 不清登录态，只给 `infoError`。

`<AuthProvider client={...}>` 可注入自定义 `AuthClient`（测试用 MemoryStorage、或多套账号体系并存）。

## 开发

```bash
npm install
npm run typecheck
npm test
npm run build
```

## 发布

推送 `react/vX.Y.Z` tag 触发 `.github/workflows/release-react.yml`（质量门校验 tag ↔ `package.json` ↔ CHANGELOG，再发布并验证 tarball 可用）。依赖 `quanttide-auth` 的版本随语言核心包升级同改。
