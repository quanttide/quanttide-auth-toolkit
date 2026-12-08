import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { AuthClient, AuthError, WAKING_HINT } from '../src/index'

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

    await expect(client.login('zhangguo', 'pw')).resolves.toBe('tok123')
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

  it('401：凭证不通过统一提示中文口径（不回显英文 OAuth 原文），不重试', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(401, {
        error: 'invalid_grant',
        error_description:
          'The provided authorization grant (e.g., authorization code, resource owner credentials) or refresh token is invalid, expired, revoked, does not match the redirection URI used in the authorization request, or was issued to another client',
      }),
    )

    const err = await client.login('u', 'p').catch((e) => e)
    expect(err).toBeInstanceOf(AuthError)
    expect(err).toMatchObject({ status: 401, message: '账号或密码错误' })
    expect(vi.mocked(fetch)).toHaveBeenCalledTimes(1)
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
    vi.mocked(fetch).mockResolvedValue(jsonResponse(401, { error: 'invalid_grant' }))
    const onRetry = vi.fn()

    await expect(client.login('u', 'p', { onRetry })).rejects.toMatchObject({ status: 401 })
    expect(onRetry).not.toHaveBeenCalled()
  })

  it('非 401 的业务失败：仍取服务端文案（message 字段也能取到）', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(400, { message: '缺少 username 参数' }))

    await expect(client.login('u', 'p')).rejects.toMatchObject({
      message: '缺少 username 参数',
      status: 400,
    })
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

    await expect(client.register('zhangguo', 'secret123')).rejects.toMatchObject({
      message: '这个用户名已被占用，换一个',
      status: 409,
    })
  })

  it('密码过短：本地化成中文口径', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(400, { error_description: 'password must be at least 6 characters' }),
    )

    await expect(client.register('zhangguo', '123')).rejects.toMatchObject({ message: '密码至少 6 位' })
  })

  it('响应缺 access_token：明确报错', async () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(jsonResponse(200, {}))

    await expect(client.register('zhangguo', 'secret123')).rejects.toMatchObject({
      message: '注册响应缺少 access_token',
    })
  })
})

describe('AuthClient 身份与登出', () => {
  it('userId：解 JWT payload 取 sub', () => {
    const client = newClient()
    vi.mocked(fetch).mockResolvedValueOnce(
      jsonResponse(200, { access_token: makeJwt({ sub: 'zhangguo' }) }),
    )

    return client.login('u', 'p').then(() => {
      expect(client.userId()).toBe('zhangguo')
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
      jsonResponse(200, { sub: 's1', username: 'zhangguo' }),
    )

    await expect(client.fetchUserInfo()).resolves.toEqual({
      sub: 's1',
      username: 'zhangguo',
      email: '',
      phone: '',
      nickname: '',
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

    await client.updateNickname('张果')
    const [url, init] = vi.mocked(fetch).mock.calls[1]
    expect(url).toBe(`${BASE}/userinfo`)
    expect(init?.method).toBe('POST')
    expect(String(init?.body)).toContain('张果')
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
