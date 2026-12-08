// 量潮身份云的 React 绑定：把登录态收成全站唯一来源。
// 账号体系、端点、失败语义、token 存储全在语言核心包 quanttide-auth，这里只管 React 状态同步：
// 装载时读 token 并拉账号信息；401（token 失效）自动退回未登录态；登录/退出后同步。
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { AuthClient, AuthError, type LoginOptions, type UserInfo } from 'quanttide-auth'

export interface AuthState {
  /** 当前 token（本地存储，未登录为 null） */
  token: string | null
  /** 账号信息（已登录且拉取成功时非空） */
  info: UserInfo | null
  /** 账号信息加载失败（非 401，如网关 5xx）：保留登录态，提示后可 reload */
  infoError: string | null
  /** 登录：成功进入登录态并拉账号信息；失败抛 AuthError，由调用方决定怎么显示 */
  login: (username: string, password: string, options?: LoginOptions) => Promise<void>
  /** 注册：成功即进登录态（包内已写入 token）并拉账号信息；失败抛 AuthError（文案已本地化） */
  register: (username: string, password: string) => Promise<void>
  /** 退出登录：清本地 token 与账号信息 */
  logout: () => void
  /** 重新拉账号信息（infoError 后重试用） */
  reload: () => Promise<void>
}

const AuthContext = createContext<AuthState | null>(null)

export interface AuthProviderProps {
  children: ReactNode
  /** 自定义客户端（测试注入 MemoryStorage、或多套账号体系并存时用）；缺省用默认配置 */
  client?: AuthClient
}

export function AuthProvider({ children, client }: AuthProviderProps) {
  // 缺省客户端按需创建：模块加载时创建会触碰 localStorage，不利于非浏览器环境
  const auth = useMemo(() => client ?? new AuthClient(), [client])
  const [token, setToken] = useState<string | null>(() => auth.token())
  const [info, setInfo] = useState<UserInfo | null>(null)
  const [infoError, setInfoError] = useState<string | null>(null)

  // 状态只在 promise 回调里更新：effect 体内同步 setState 会触发级联渲染
  const load = useCallback(
    (current: string): Promise<void> =>
      auth.fetchUserInfo().then(
        (next) => {
          setInfo(next)
          setInfoError(null)
        },
        (err: unknown) => {
          // token 失效：清本地留痕并退回未登录态，页面按未登录展示
          if (err instanceof AuthError && err.status === 401) {
            auth.logout()
            setToken(null)
            setInfo(null)
            return
          }
          setInfoError('加载账号信息失败，请稍后重试')
        },
      ),
    [auth],
  )

  useEffect(() => {
    if (token) {
      void load(token)
    }
  }, [token, load])

  const login = useCallback(
    async (username: string, password: string, options?: LoginOptions) => {
      await auth.login(username, password, options)
      setToken(auth.token())
    },
    [auth],
  )

  const register = useCallback(
    async (username: string, password: string) => {
      await auth.register(username, password)
      setToken(auth.token())
    },
    [auth],
  )

  const logout = useCallback(() => {
    auth.logout()
    setToken(null)
    setInfo(null)
    setInfoError(null)
  }, [auth])

  const reload = useCallback(async () => {
    if (token) {
      await load(token)
    }
  }, [load, token])

  const value: AuthState = { token, info, infoError, login, register, logout, reload }
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

/** 取登录态：必须在 AuthProvider 内使用 */
export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error('useAuth 必须在 AuthProvider 内使用')
  }
  return ctx
}

export { AuthError, WAKING_HINT, CREDENTIAL_HINT, DEFAULT_BASE_URL } from 'quanttide-auth'
export type { UserInfo, LoginOptions, RetryInfo, AuthClientOptions } from 'quanttide-auth'
