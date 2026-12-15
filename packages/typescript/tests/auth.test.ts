import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { AuthClient, AuthError, DISABLED_HINT, WAKING_HINT } from '../src/index'

const BASE = 'https://api.quanttide.com/qtcloud-auth'

class MemoryStorage implements Pick<Storage, 'getItem' | 'setItem' | 'removeItem'> {
  private map = new Map<string, string>()
  getItem(key: string): string | null {
    return this.map.get(key) ?? null
  }
  setItem(key: string, value: string): void {
    this.map.set(key, value)
  }
  removeItem(key: string): void {
    this.map.delete(key)
  }
}

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

function emptyResponse(status: number): Response {
  return new Response(null, { status })
}

function makeJwt(payload: Record<string, unknown>): string {
  const encode = (obj: Record<string, unknown>) =>
    btoa(JSON.stringify(obj)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
  return `${encode({ alg: 'HS256' })}.${encode(payload)}.sig`
}

function newClient(options?: ConstructorParameters<typeof AuthClient>[0]): AuthClient {
  return new AuthClient({ baseUrl: BASE, storage: new MemoryStorage(), ...options })
}

// 已登录的客户端：令牌接口都要带 Bearer，先种一个 token
function newAuthedClient(): AuthClient {
  const storage = new MemoryStorage()
  storage.setItem('quanttide-auth-jwt', 'jwt-1')
  return new AuthClient({ baseUrl: BASE, storage })
}

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn())
  vi.useFakeTimers()
})

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('AuthClient.login', () => {
  it('登录成功：token 存入默认键并返回', async () => {
    const storage = new MemoryStorage()
    const client = new AuthClient({ baseUrl: BASE, storage })
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { access_token: 'tok123' }))

    await expect(client.login('alice', 'pw')).resolves.toBe('tok123')
    expect(storage.getItem('quanttide-auth-jwt')).toBe('tok123')
    expect(client.hasToken()).toBe(true)
  })

  it('请求走 /oauth/token 表单格式', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { access_token: 't' }))

    await client.login('u', 'p')
    const [url, init] = vi.mocked(fetch).mock.calls[0]
    expect(url).toBe(`${BASE}/oauth/token`)
    expect(init?.method).toBe('POST')
    expect(String(init?.headers && (init.headers as Record<string, string>)['Content-Type'])).toBe(
      'application/x-www-form-urlencoded',
    )
    expect(String(init?.body)).toContain('grant_type=password')
  })

  it('400 invalid_grant：凭证不通过统一提示中文口径（不回显英文 OAuth 原文），不重试', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(400, {
        error: 'invalid_grant',
        error_description:
          'The provided authorization grant (e.g., authorization code, resource owner credentials) or refresh token is invalid, expired, revoked, does not match the redirection URI used in the authorization request, or was issued to another client',
      }),
    )

    const err = await client.login('u', 'p').catch((e) => e)
    expect(err).toBeInstanceOf(AuthError)
    expect(err).toMatchObject({ status: 400, message: '账号或密码错误' })
    expect(vi.mocked(fetch)).toHaveBeenCalledTimes(1)
  })

  it('旧版 401：仍按凭证不通过处理', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(401, { error: 'invalid_grant' }))

    await expect(client.login('u', 'p')).rejects.toMatchObject({ message: '账号或密码错误', status: 401 })
  })

  it('504 冷启动：自动唤醒重试后成功', async () => {
    const client = newClient()
    vi.mocked(fetch)
      .mockResolvedValueOnce(jsonResponse(504, { error: 'gateway timeout' }))
      .mockResolvedValueOnce(jsonResponse(200, { access_token: 'after-wake' }))

    const pending = client.login('u', 'p')
    await vi.advanceTimersByTimeAsync(3000)
    await expect(pending).resolves.toBe('after-wake')
    expect(vi.mocked(fetch)).toHaveBeenCalledTimes(2)
  })

  it('唤醒重试耗尽：抛出最后一次的 waking 错误', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValue(jsonResponse(503, {}))

    const pending = client.login('u', 'p')
    const caught = pending.catch((e) => e)
    await vi.advanceTimersByTimeAsync(6000)
    await expect(caught).resolves.toMatchObject({ status: 503, waking: true })
    expect(vi.mocked(fetch)).toHaveBeenCalledTimes(3)
  })

  it('唤醒重试：onRetry 回报进度与成品文案（含第 n/N 次）', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValue(jsonResponse(504, {}))
    const seen: Array<{ attempt: number; retries: number; hint: string }> = []

    const pending = client.login('u', 'p', {
      onRetry: (info) => seen.push(info),
    })
    const caught = pending.catch((e) => e)
    await vi.advanceTimersByTimeAsync(6000)
    await caught

    // 三次尝试：前两次失败后各回调一次，第 3 次失败不再重试
    expect(seen.map((s) => s.attempt)).toEqual([2, 3])
    expect(seen[0].hint).toContain('第 2/3 次重试')
    expect(seen[1].hint).toContain('第 3/3 次重试')
  })

  it('WAKING_HINT：终态提示口径由包提供（各站共用）', () => {
    expect(WAKING_HINT).toBe('认证服务正在唤醒（首次访问约 1 分钟），请稍后重试')
  })

  it('凭证错误不触发 onRetry', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValue(jsonResponse(400, { error: 'invalid_grant' }))
    const onRetry = vi.fn()

    await expect(client.login('u', 'p', { onRetry })).rejects.toMatchObject({ status: 400 })
    expect(onRetry).not.toHaveBeenCalled()
  })

  it('非凭证的业务失败：仍取服务端文案（message 字段也能取到）', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(400, { message: '缺少 username 参数' }))

    await expect(client.login('u', 'p')).rejects.toMatchObject({
      message: '缺少 username 参数',
      status: 400,
    })
  })
})

describe('AuthClient 长期令牌', () => {
  it('创建：POST /tokens 带登录态，返回明文并映射字段', async () => {
    const client = newAuthedClient()
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(201, {
        id: 'p1',
        name: 'workbuddy 连接器',
        prefix: 'qtpat_AAAAAAA',
        token: 'qtpat_AAAAAAAAAAAAAAAA',
        created_at: '2026-12-08T10:00:00Z',
        expires_at: '2027-12-08T10:00:00Z',
      }),
    )

    const created = await client.createToken({ name: 'workbuddy 连接器', expiresInDays: 365 })

    const [url, init] = vi.mocked(fetch).mock.calls[0]
    expect(String(url)).toBe(`${BASE}/tokens`)
    expect(init?.method).toBe('POST')
    expect(JSON.parse(String(init?.body))).toEqual({ name: 'workbuddy 连接器', expires_in_days: 365 })
    expect((init?.headers as Record<string, string>)['Authorization']).toBe('Bearer jwt-1')
    expect(created.token).toBe('qtpat_AAAAAAAAAAAAAAAA')
    expect(created.createdAt).toBe('2026-12-08T10:00:00Z')
    expect(created.expiresAt).toBe('2027-12-08T10:00:00Z')
  })

  it('创建：不填名字与天数时给服务端默认值（空名、0 天）', async () => {
    const client = newAuthedClient()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(201, { id: 'p1', token: 'qtpat_x' }))

    await client.createToken()

    const [, init] = vi.mocked(fetch).mock.calls[0]
    expect(JSON.parse(String(init?.body))).toEqual({ name: '', expires_in_days: 0 })
  })

  it('创建：响应缺 token 明确报错', async () => {
    const client = newAuthedClient()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(201, { id: 'p1' }))

    await expect(client.createToken()).rejects.toMatchObject({ message: '创建令牌的响应缺少 token' })
  })

  it('列表：把下划线字段映射成驼峰，已撤销的也返回', async () => {
    const client = newAuthedClient()
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(200, {
        tokens: [
          { id: 'p1', name: '甲', prefix: 'qtpat_AAA', created_at: 'c1', revoked_at: 'r1' },
          { id: 'p2', name: '乙', prefix: 'qtpat_BBB', created_at: 'c2', last_used_at: 'u2' },
        ],
      }),
    )

    const tokens = await client.listTokens()

    expect(tokens).toEqual([
      { id: 'p1', name: '甲', prefix: 'qtpat_AAA', createdAt: 'c1', expiresAt: undefined, revokedAt: 'r1', lastUsedAt: undefined },
      { id: 'p2', name: '乙', prefix: 'qtpat_BBB', createdAt: 'c2', expiresAt: undefined, revokedAt: undefined, lastUsedAt: 'u2' },
    ])
  })

  it('列表：响应缺 tokens 字段时返回空数组', async () => {
    const client = newAuthedClient()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, {}))

    await expect(client.listTokens()).resolves.toEqual([])
  })

  it('撤销：DELETE /tokens/{id}，204 视为成功', async () => {
    const client = newAuthedClient()
    vi.mocked(fetch).mockResolvedValueOnce(new Response(null, { status: 204 }))

    await expect(client.revokeToken('p 1/乱码')).resolves.toBeUndefined()
    const [url, init] = vi.mocked(fetch).mock.calls[0]
    expect(String(url)).toBe(`${BASE}/tokens/p%201%2F%E4%B9%B1%E7%A0%81`)
    expect(init?.method).toBe('DELETE')
  })

  it('撤销：缺 id 直接报错，不发请求', async () => {
    const client = newAuthedClient()

    await expect(client.revokeToken('')).rejects.toMatchObject({ message: '缺少令牌 id' })
    expect(fetch).not.toHaveBeenCalled()
  })

  it('未登录：不发请求，抛 401', async () => {
    const client = new AuthClient({ baseUrl: BASE, storage: new MemoryStorage() })

    await expect(client.listTokens()).rejects.toMatchObject({ message: '未登录', status: 401 })
    expect(fetch).not.toHaveBeenCalled()
  })
})

describe('AuthClient.register', () => {
  it('注册成功：写 token 并返回（注册即登录态）', async () => {
    const storage = new MemoryStorage()
    const client = new AuthClient({ baseUrl: BASE, storage })
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { access_token: 'reg-token' }))

    await expect(client.register('newuser', 'secret123')).resolves.toBe('reg-token')
    expect(storage.getItem('quanttide-auth-jwt')).toBe('reg-token')
  })

  it('请求走 POST /oauth/register JSON', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { access_token: 't' }))

    await client.register('newuser', 'secret123')
    const [url, init] = vi.mocked(fetch).mock.calls[0]
    expect(String(url)).toBe(`${BASE}/oauth/register`)
    expect(init?.method).toBe('POST')
    expect(JSON.parse(String(init?.body))).toEqual({ username: 'newuser', password: 'secret123' })
  })

  it('用户名被占用：服务端英文描述本地化', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(409, { error: 'invalid_request', error_description: 'username already registered' }),
    )

    await expect(client.register('alice', 'secret123')).rejects.toMatchObject({
      message: '这个用户名已被占用，换一个',
      status: 409,
    })
  })

  it('密码过短：本地化成中文口径', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(400, { error_description: 'password must be at least 6 characters' }),
    )

    await expect(client.register('alice', '123')).rejects.toMatchObject({ message: '密码至少 6 位' })
  })

  it('响应缺 access_token：明确报错', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, {}))

    await expect(client.register('alice', 'secret123')).rejects.toMatchObject({
      message: '注册响应缺少 access_token',
    })
  })
})

describe('AuthClient 身份与登出', () => {
  it('userId：解 JWT payload 取 sub', () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(200, { access_token: makeJwt({ sub: 'alice' }) }),
    )

    return client.login('u', 'p').then(() => {
      expect(client.userId()).toBe('alice')
    })
  })

  it('userId：无 token 或坏 token 返回 null', () => {
    const client = newClient()
    expect(client.userId()).toBeNull()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { access_token: 'not-a-jwt' }))
    return client.login('u', 'p').then(() => {
      expect(client.userId()).toBeNull()
    })
  })

  it('logout：清除 token', async () => {
    const storage = new MemoryStorage()
    const client = new AuthClient({ baseUrl: BASE, storage })
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { access_token: 't' }))
    await client.login('u', 'p')

    client.logout()
    expect(client.token()).toBeNull()
    expect(storage.getItem('quanttide-auth-jwt')).toBeNull()
  })
})

describe('AuthClient 账号信息', () => {
  async function login(client: AuthClient): Promise<void> {
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { access_token: 't' }))
    await client.login('u', 'p')
  }

  it('fetchUserInfo：Bearer 请求 /userinfo，字段补默认空串', async () => {
    const client = newClient()
    await login(client)
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(200, { sub: 's1', username: 'alice' }),
    )

    await expect(client.fetchUserInfo()).resolves.toEqual({
      sub: 's1',
      username: 'alice',
      email: '',
      email_verified: false,
      phone: '',
      nickname: '',
      is_active: true,
      updated_at: '',
    })
    const [url, init] = vi.mocked(fetch).mock.calls[1]
    expect(url).toBe(`${BASE}/userinfo`)
    expect((init?.headers as Record<string, string>)['Authorization']).toBe('Bearer t')
  })

  it('未登录调账号接口：抛未登录错误（带 401）且不发请求', async () => {
    const client = newClient()
    await expect(client.fetchUserInfo()).rejects.toMatchObject({ message: '未登录', status: 401 })
    expect(vi.mocked(fetch)).not.toHaveBeenCalled()
  })

  it('updateNickname：POST 而非 PATCH（传统网关不支持）', async () => {
    const client = newClient()
    await login(client)
    vi.mocked(fetch).mockResolvedValueOnce(emptyResponse(204))

    await client.updateNickname('小明')
    const [url, init] = vi.mocked(fetch).mock.calls[1]
    expect(url).toBe(`${BASE}/userinfo`)
    expect(init?.method).toBe('POST')
    expect(String(init?.body)).toContain('小明')
  })

  it('changePassword：POST JSON old_password/new_password', async () => {
    const client = newClient()
    await login(client)
    vi.mocked(fetch).mockResolvedValueOnce(emptyResponse(204))

    await client.changePassword('old', 'new')
    const [url, init] = vi.mocked(fetch).mock.calls[1]
    expect(url).toBe(`${BASE}/oauth/password/change`)
    expect(init?.method).toBe('POST')
    expect(JSON.parse(String(init?.body))).toEqual({ old_password: 'old', new_password: 'new' })
  })

  it('改密失败：取服务端错误信息', async () => {
    const client = newClient()
    await login(client)
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(400, { error_description: '原密码不正确' }),
    )

    await expect(client.changePassword('old', 'new')).rejects.toMatchObject({
      status: 400,
      message: '原密码不正确',
    })
  })
})

describe('AuthClientOptions', () => {
  it('自定义 storageKey 与 baseUrl 去尾斜杠', async () => {
    const storage = new MemoryStorage()
    const client = new AuthClient({ baseUrl: 'https://x.example.com/', storageKey: 'my_token', storage })
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { access_token: 't' }))

    await client.login('u', 'p')
    const [url] = vi.mocked(fetch).mock.calls[0]
    expect(String(url)).toBe('https://x.example.com/oauth/token')
    expect(storage.getItem('my_token')).toBe('t')
  })

  it('AuthError.waking：仅 502/503/504', () => {
    expect(new AuthError('a', 502).waking).toBe(true)
    expect(new AuthError('a', 503).waking).toBe(true)
    expect(new AuthError('a', 504).waking).toBe(true)
    expect(new AuthError('a', 401).waking).toBe(false)
    expect(new AuthError('a').waking).toBe(false)
  })
})


describe('AuthClient 邮箱验证与停用', () => {
  async function login(client: AuthClient): Promise<void> {
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { access_token: 't' }))
    await client.login('u', 'p')
  }

  it('sendEmailCode：POST /oauth/email/send，带 Bearer', async () => {
    const client = newClient()
    await login(client)
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { message: 'code sent' }))

    await client.sendEmailCode()

    const [url, init] = vi.mocked(fetch).mock.calls[1]
    expect(url).toBe(`${BASE}/oauth/email/send`)
    expect(init?.method).toBe('POST')
    expect((init?.headers as Record<string, string>)['Authorization']).toBe('Bearer t')
  })

  it('sendEmailCode：429 抛出限流原文', async () => {
    const client = newClient()
    await login(client)
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(429, { error: 'rate_limit', error_description: 'retry after 60 seconds' }),
    )

    await expect(client.sendEmailCode()).rejects.toMatchObject({
      message: 'retry after 60 seconds',
      status: 429,
    })
  })

  it('verifyEmail：POST /oauth/email/verify 带 code', async () => {
    const client = newClient()
    await login(client)
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, { email_verified: true }))

    await client.verifyEmail('123456')

    const [url, init] = vi.mocked(fetch).mock.calls[1]
    expect(url).toBe(`${BASE}/oauth/email/verify`)
    expect(init?.body).toBe(JSON.stringify({ code: '123456' }))
  })

  it('verifyEmail：错误码翻成中文', async () => {
    const client = newClient()
    await login(client)
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(400, { error: 'invalid_grant', error_description: 'invalid or expired verification code' }),
    )

    await expect(client.verifyEmail('000000')).rejects.toMatchObject({
      message: '验证码无效或已过期',
      status: 400,
    })
  })

  it('停用账号：account_disabled 翻成中文提示', async () => {
    const client = newClient()
    await login(client)
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(401, { error: 'account_disabled', error_description: '账号已停用' }),
    )

    await expect(client.sendEmailCode()).rejects.toMatchObject({
      message: DISABLED_HINT,
      status: 401,
    })
  })
})
