// 量潮身份云客户端 SDK：登录、token 存储、身份解析、账号信息。
// 覆盖身份云公开端点（见 packages/typescript/README.md）；
// 运维端点（/admin/*）不经过客户端，不在本包范围。

const TOKEN_STORAGE_KEY = 'quanttide-auth-jwt'

/** 唤醒重试默认值：与 auth lite / auth studio 的参考实现一致（3 次 × 3 秒） */
const DEFAULT_RETRIES = 3
const DEFAULT_RETRY_DELAY_MS = 3000

/** 冷启动唤醒的终态提示：重试耗尽后直接展示给用户（各站共用同一句口径） */
export const WAKING_HINT = '认证服务正在唤醒（首次访问约 1 分钟），请稍后重试'

/** 登录凭证不通过的统一提示：服务端返回的是英文 OAuth 原文，不上界面 */
export const CREDENTIAL_HINT = '账号或密码错误'

/** 账号停用的统一提示：服务端给 account_disabled，同样不上英文原文 */
export const DISABLED_HINT = '账号已停用，请联系管理员'

/** 注册失败的常见口径：服务端按校验返回英文描述，这里翻成用户看得懂的话（各站不再各写映射表） */
const REGISTER_ERRORS: ReadonlyArray<readonly [string, string]> = [
  ['username already registered', '这个用户名已被占用，换一个'],
  ['username must be 3-64', '用户名要 3—64 个字符'],
  ['password must be at least 6', '密码至少 6 位'],
  ['email already registered', '这个邮箱已注册过'],
  ['phone already registered', '这个手机号已注册过'],
]

/** 鉴权类失败的英文原文翻成中文：停用、验证码无效/过期 */
function localizeAuthError(message: string): string {
  // 服务端 error=account_disabled、error_description 给中文；两种都要认
  if (message.includes('account_disabled') || message.includes('账号已停用')) return DISABLED_HINT
  if (message.includes('invalid or expired verification code')) return '验证码无效或已过期'
  if (message.includes('邮箱已验证')) return '邮箱已验证'
  return message
}

function localizeRegisterError(message: string): string {
  for (const [needle, text] of REGISTER_ERRORS) {
    if (message.includes(needle)) return text
  }
  return message
}

/** 重试中的进度提示（由包生成，页面不再自己拼 attempt/retries） */
function retryHint(attempt: number, retries: number): string {
  return `认证服务正在唤醒（首次访问约 1 分钟），第 ${attempt}/${retries} 次重试…`
}

type ImportMetaLike = { env?: Record<string, string | undefined> }
const metaEnv = (import.meta as unknown as ImportMetaLike).env

/** 本地联调地址：开发模式下的缺省 */
const LOCAL_BASE_URL = 'http://localhost:8080'

/** 生产地址：身份云自己的固定入口，与 api.quanttide.com 上的网关一致 */
const PROD_BASE_URL = 'https://api.quanttide.com/qtcloud-auth'

/**
 * 默认身份云地址：构建注入 QTCLOUD_AUTH_BASE_URL 优先（不带 VITE_ 前缀，仓库约定），
 * 未注入时按模式取——开发模式回本地联调，正式构建回生产入口。
 * 页面要指别的地址，就直接给 AuthClient 传 baseUrl。
 */
export const DEFAULT_BASE_URL: string =
  metaEnv?.QTCLOUD_AUTH_BASE_URL?.trim() || (metaEnv?.DEV ? LOCAL_BASE_URL : PROD_BASE_URL)

/** 登录异常：携带状态码与服务端错误信息 */
export class AuthError extends Error {
  constructor(
    message: string,
    readonly status?: number,
  ) {
    super(message)
  }

  /** 网关 502/503/504：共享 RDS Serverless 冷启动在唤醒，等一会儿重试即可恢复 */
  get waking(): boolean {
    return this.status === 502 || this.status === 503 || this.status === 504
  }
}

export interface UserInfo {
  sub: string
  username: string
  email: string
  /** 邮箱是否已验证；未验证时页面应提供验证入口 */
  email_verified: boolean
  phone: string
  nickname: string
  /** 账号是否可用；false 表示已停用（受保护资源请求一律 401 account_disabled） */
  is_active: boolean
  /** 账号最后修改时间（RFC 3339）；建号时与创建时间同值 */
  updated_at: string
}

export interface LoginOptions {
  /** 最大尝试次数（含首次），默认 3 */
  retries?: number
  /** 唤醒重试间隔毫秒，默认 3000 */
  retryDelayMs?: number
  /** 每次唤醒重试前的回调：页面据此提示「正在唤醒，第 n/N 次重试」，不必自己写重试循环 */
  onRetry?: (info: RetryInfo) => void
}

/** 唤醒重试进度：即将第 attempt 次尝试（已失败 attempt-1 次），delayMs 后重试；hint 为可直接展示的文案 */
export interface RetryInfo {
  attempt: number
  retries: number
  delayMs: number
  hint: string
}

/** 长期访问令牌（列表项）：不含明文，也不含哈希 */
export interface PersonalToken {
  id: string
  name: string
  prefix: string
  createdAt: string
  expiresAt?: string
  revokedAt?: string
  lastUsedAt?: string
}

/** 新建令牌的返回：token 明文只在这里出现一次，关掉就再也拿不到 */
export interface CreatedPersonalToken {
  id: string
  name: string
  prefix: string
  token: string
  createdAt: string
  expiresAt?: string
}

/** 新建令牌的选项 */
export interface CreateTokenOptions {
  /** 令牌名，用于辨认（如「workbuddy 连接器」），默认「未命名令牌」 */
  name?: string
  /** 有效期天数，0 或不填表示不过期 */
  expiresInDays?: number
}

export interface AuthClientOptions {
  /** 身份云地址，默认 DEFAULT_BASE_URL */
  baseUrl?: string
  /** token 本地存储键，默认 quanttide-auth-jwt */
  storageKey?: string
  /** 存储实现，默认 localStorage（传入可适配非浏览器环境） */
  storage?: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>
}

export class AuthClient {
  private readonly baseUrl: string
  private readonly storageKey: string
  private readonly storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>

  constructor(options: AuthClientOptions = {}) {
    this.baseUrl = (options.baseUrl ?? DEFAULT_BASE_URL).replace(/\/$/, '')
    this.storageKey = options.storageKey ?? TOKEN_STORAGE_KEY
    this.storage = options.storage ?? defaultStorage()
  }

  /** 当前 token（本地存储，未登录返回 null） */
  token(): string | null {
    return this.storage.getItem(this.storageKey)
  }

  /** 是否已持有 token */
  hasToken(): boolean {
    return this.token() !== null
  }

  /** 当前登录者：解 JWT payload 取 sub（兼容 user_id / userId），无 token 或解析失败返回 null */
  userId(): string | null {
    const token = this.token()
    if (!token) return null
    const parts = token.split('.')
    if (parts.length < 2) return null
    try {
      const payload = JSON.parse(decodeBase64Url(parts[1])) as Record<string, unknown>
      const subject = payload['sub'] ?? payload['user_id'] ?? payload['userId']
      return typeof subject === 'string' && subject.length > 0 ? subject : null
    } catch {
      return null
    }
  }

  /** 账号密码登录（/oauth/token，grant_type=password）；502/503/504 自动唤醒重试 */
  async login(username: string, password: string, options: LoginOptions = {}): Promise<string> {
    const retries = options.retries ?? DEFAULT_RETRIES
    const retryDelayMs = options.retryDelayMs ?? DEFAULT_RETRY_DELAY_MS
    let lastError: AuthError | null = null
    for (let attempt = 1; attempt <= retries; attempt++) {
      try {
        return await this.loginOnce(username, password)
      } catch (err) {
        lastError = err instanceof AuthError ? err : new AuthError(String(err))
        if (!lastError.waking || attempt === retries) throw lastError
        options.onRetry?.({ attempt: attempt + 1, retries, delayMs: retryDelayMs, hint: retryHint(attempt + 1, retries) })
        await sleep(retryDelayMs)
      }
    }
    throw lastError as AuthError
  }

  /**
   * 注册账号（POST /oauth/register，JSON username/password）：用户名 3—64 位、密码至少 6 位。
   * 成功即写入本地 token 并返回——注册即进登录态；失败文案按注册口径本地化。
   */
  async register(username: string, password: string): Promise<string> {
    const resp = await fetch(`${this.baseUrl}/oauth/register`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username, password }),
    })
    if (!resp.ok) {
      throw new AuthError(localizeRegisterError(await errorMessage(resp)), resp.status)
    }
    const body = (await resp.json()) as { access_token?: string }
    if (!body.access_token) {
      throw new AuthError('注册响应缺少 access_token')
    }
    this.storage.setItem(this.storageKey, body.access_token)
    return body.access_token
  }

  /** 登出（清除本地 token） */
  logout(): void {
    this.storage.removeItem(this.storageKey)
  }

  /** 账号信息（GET /userinfo，Bearer） */
  async fetchUserInfo(): Promise<UserInfo> {
    const resp = await this.authedFetch(`${this.baseUrl}/userinfo`)
    if (!resp.ok) {
      throw new AuthError(`获取账号信息失败（HTTP ${resp.status}）`, resp.status)
    }
    const body = (await resp.json()) as Partial<UserInfo>
    return {
      sub: body.sub ?? '',
      username: body.username ?? '',
      email: body.email ?? '',
      email_verified: body.email_verified ?? false,
      phone: body.phone ?? '',
      nickname: body.nickname ?? '',
      is_active: body.is_active ?? true,
      updated_at: body.updated_at ?? '',
    }
  }

  /** 改昵称：用 POST 而非 PATCH——传统版 API 网关不支持 PATCH 方法（网关实测报错） */
  async updateNickname(nickname: string): Promise<void> {
    const resp = await this.authedFetch(`${this.baseUrl}/userinfo`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ nickname }),
    })
    if (!resp.ok) {
      throw new AuthError(await errorMessage(resp), resp.status)
    }
  }

  /**
   * 发邮箱验证码（POST /oauth/email/send）：只发到账号自己的邮箱，调用方不能指定收件人。
   * 同址 60 秒限流（429），码 5 分钟过期。
   */
  async sendEmailCode(): Promise<void> {
    const resp = await this.authedFetch(`${this.baseUrl}/oauth/email/send`, { method: 'POST' })
    if (!resp.ok) {
      throw new AuthError(localizeAuthError(await errorMessage(resp)), resp.status)
    }
  }

  /** 验邮箱（POST /oauth/email/verify）：通过后 email_verified 变 true */
  async verifyEmail(code: string): Promise<void> {
    const resp = await this.authedFetch(`${this.baseUrl}/oauth/email/verify`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ code }),
    })
    if (!resp.ok) {
      throw new AuthError(localizeAuthError(await errorMessage(resp)), resp.status)
    }
  }

  /** 改密码（POST /oauth/password/change） */
  async changePassword(oldPassword: string, newPassword: string): Promise<void> {
    const resp = await this.authedFetch(`${this.baseUrl}/oauth/password/change`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ old_password: oldPassword, new_password: newPassword }),
    })
    if (!resp.ok) {
      throw new AuthError(await errorMessage(resp), resp.status)
    }
  }

  /**
   * 创建长期访问令牌（POST /tokens）：给浏览器之外的客户端用（连接器、Agent、CI）。
   * 明文只在返回值里出现一次，之后只能看到前缀；令牌可随时撤销。
   */
  async createToken(options: CreateTokenOptions = {}): Promise<CreatedPersonalToken> {
    const resp = await this.authedFetch(`${this.baseUrl}/tokens`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: options.name ?? '', expires_in_days: options.expiresInDays ?? 0 }),
    })
    if (!resp.ok) {
      throw new AuthError(await errorMessage(resp), resp.status)
    }
    const body = (await resp.json()) as {
      id?: string
      name?: string
      prefix?: string
      token?: string
      created_at?: string
      expires_at?: string
    }
    if (!body.token) {
      throw new AuthError('创建令牌的响应缺少 token')
    }
    return {
      id: body.id ?? '',
      name: body.name ?? '',
      prefix: body.prefix ?? '',
      token: body.token,
      createdAt: body.created_at ?? '',
      expiresAt: body.expires_at,
    }
  }

  /** 列出本人的长期访问令牌（GET /tokens）；按创建时间倒序，已撤销的也在列 */
  async listTokens(): Promise<PersonalToken[]> {
    const resp = await this.authedFetch(`${this.baseUrl}/tokens`)
    if (!resp.ok) {
      throw new AuthError(await errorMessage(resp), resp.status)
    }
    const body = (await resp.json()) as { tokens?: unknown }
    const rows = Array.isArray(body.tokens) ? body.tokens : []
    return rows.map((row) => {
      const t = row as Record<string, unknown>
      return {
        id: typeof t.id === 'string' ? t.id : '',
        name: typeof t.name === 'string' ? t.name : '',
        prefix: typeof t.prefix === 'string' ? t.prefix : '',
        createdAt: typeof t.created_at === 'string' ? t.created_at : '',
        expiresAt: typeof t.expires_at === 'string' ? t.expires_at : undefined,
        revokedAt: typeof t.revoked_at === 'string' ? t.revoked_at : undefined,
        lastUsedAt: typeof t.last_used_at === 'string' ? t.last_used_at : undefined,
      }
    })
  }

  /** 撤销长期访问令牌（DELETE /tokens/{id}）：即时生效，重复撤销也算成功 */
  async revokeToken(id: string): Promise<void> {
    if (!id) {
      throw new AuthError('缺少令牌 id')
    }
    const resp = await this.authedFetch(`${this.baseUrl}/tokens/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    })
    if (!resp.ok) {
      throw new AuthError(await errorMessage(resp), resp.status)
    }
  }

  private async authedFetch(url: string, init?: RequestInit): Promise<Response> {
    const token = this.token()
    if (!token) {
      // 带 401 状态码：页面统一按「回登录态」处理，无需先判断 hasToken()
      throw new AuthError('未登录', 401)
    }
    return fetch(url, {
      ...init,
      headers: { ...init?.headers, Authorization: `Bearer ${token}` },
    })
  }

  private async loginOnce(username: string, password: string): Promise<string> {
    const resp = await fetch(`${this.baseUrl}/oauth/token`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: new URLSearchParams({
        grant_type: 'password',
        username,
        password,
      }),
    })
    		if (!resp.ok) {
    			const body = await errorBody(resp)
    			// /oauth/token 的凭证不通过：RFC 6749 §5.2 规定为 400 invalid_grant（兼容旧版 401）；
    			// 给用户中文口径，服务端那段英文 OAuth 原文留在网络面板/日志，不进界面
    			if (resp.status === 401 || (resp.status === 400 && body.error === 'invalid_grant')) {
    				throw new AuthError(CREDENTIAL_HINT, resp.status)
    			}
    			throw new AuthError(errorMessageFrom(body, resp.status), resp.status)
    		}
    const body = (await resp.json()) as { access_token?: string }
    if (!body.access_token) {
      throw new AuthError('登录响应缺少 access_token')
    }
    this.storage.setItem(this.storageKey, body.access_token)
    return body.access_token
  }
}

function defaultStorage(): Pick<Storage, 'getItem' | 'setItem' | 'removeItem'> {
  if (typeof localStorage === 'undefined') {
    throw new Error('当前环境无 localStorage，请在构造 AuthClient 时传入 options.storage')
  }
  return localStorage
}

function decodeBase64Url(segment: string): string {
  const base64 = segment.replace(/-/g, '+').replace(/_/g, '/')
  const padded = base64 + '='.repeat((4 - (base64.length % 4)) % 4)
  const bytes = Uint8Array.from(atob(padded), (c) => c.charCodeAt(0))
  return new TextDecoder().decode(bytes)
}

type ErrorBody = {
  error_description?: string
  error?: string
  message?: string
  detail?: string
}

async function errorBody(resp: Response): Promise<ErrorBody> {
  try {
    return (await resp.json()) as ErrorBody
  } catch {
    return {}
  }
}

function errorMessageFrom(body: ErrorBody, status: number): string {
  return body.error_description ?? body.error ?? body.message ?? body.detail ?? `HTTP ${status}`
}

// 服务端错误字段的实际形状不统一：OAuth 风格 error/error_description、
// 网关或框架风格 message/detail。宽容读取，避免把可读原因吞成「HTTP 401」。
async function errorMessage(resp: Response): Promise<string> {
  return errorMessageFrom(await errorBody(resp), resp.status)
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}
