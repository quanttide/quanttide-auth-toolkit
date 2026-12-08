import { describe, it, expect, afterEach, beforeEach, vi } from 'vitest'
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import { AuthClient } from 'quanttide-auth'
import { AuthProvider, useAuth } from '../src/index'

const BASE = 'https://api.quanttide.com/qtcloud-auth'

const USERINFO = {
  sub: 'u-1',
  username: 'zhangguo',
  email: 'zhangguo@example.com',
  phone: '13800000000',
  nickname: '量潮同学',
}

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

// 受控探针：把登录态摊在 DOM 上，断言只看 state，不引入任何 UI 约定
function Probe() {
  const { token, info, infoError, login, register, logout, reload } = useAuth()
  return (
    <div>
      <span data-testid="token">{token ?? 'none'}</span>
      <span data-testid="nickname">{info?.nickname ?? 'none'}</span>
      <span data-testid="infoError">{infoError ?? 'none'}</span>
      <button type="button" onClick={() => void login('zhangguo', 'secret').catch(() => {})}>
        登录
      </button>
      <button type="button" onClick={() => void register('newuser', 'secret123').catch(() => {})}>
        注册
      </button>
      <button type="button" onClick={logout}>
        退出
      </button>
      <button type="button" onClick={() => void reload()}>
        重试
      </button>
    </div>
  )
}

function renderWith(storage: MemoryStorage) {
  const client = new AuthClient({ baseUrl: BASE, storage })
  render(
    <AuthProvider client={client}>
      <Probe />
    </AuthProvider>,
  )
  return { client, storage }
}

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn())
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

describe('AuthProvider 装载', () => {
  it('无 token：未登录态，不发请求', async () => {
    renderWith(new MemoryStorage())
    expect(screen.getByTestId('token').textContent).toBe('none')
    expect(vi.mocked(fetch)).not.toHaveBeenCalled()
  })

  it('有 token：拉账号信息并渲染', async () => {
    const storage = new MemoryStorage()
    storage.setItem('tok', 'jwt-1')
    const client = new AuthClient({ baseUrl: BASE, storage, storageKey: 'tok' })
    vi.mocked(fetch).mockResolvedValue(jsonResponse(200, USERINFO))

    render(
      <AuthProvider client={client}>
        <Probe />
      </AuthProvider>,
    )

    expect(await screen.findByText('量潮同学')).toBeTruthy()
    expect(screen.getByTestId('infoError').textContent).toBe('none')
  })

  it('token 失效（401）：自动退登录态并清本地 token', async () => {
    const storage = new MemoryStorage()
    storage.setItem('tok', 'jwt-expired')
    const client = new AuthClient({ baseUrl: BASE, storage, storageKey: 'tok' })
    vi.mocked(fetch).mockResolvedValue(jsonResponse(401, { error: 'invalid_token' }))

    render(
      <AuthProvider client={client}>
        <Probe />
      </AuthProvider>,
    )

    await waitFor(() => expect(screen.getByTestId('token').textContent).toBe('none'))
    expect(storage.getItem('tok')).toBeNull()
  })

  it('网关 5xx：保留登录态，给出 infoError', async () => {
    const storage = new MemoryStorage()
    storage.setItem('tok', 'jwt-1')
    const client = new AuthClient({ baseUrl: BASE, storage, storageKey: 'tok' })
    vi.mocked(fetch).mockResolvedValue(jsonResponse(500, {}))

    render(
      <AuthProvider client={client}>
        <Probe />
      </AuthProvider>,
    )

    expect(await screen.findByText('加载账号信息失败，请稍后重试')).toBeTruthy()
    expect(screen.getByTestId('token').textContent).toBe('jwt-1')
  })
})

describe('AuthProvider 登录与退出', () => {
  it('登录成功：token 进状态，随后拉到账号信息', async () => {
    const storage = new MemoryStorage()
    vi.mocked(fetch)
      .mockResolvedValueOnce(jsonResponse(200, { access_token: 'jwt-new' }))
      .mockResolvedValueOnce(jsonResponse(200, USERINFO))

    renderWith(storage)
    await act(async () => {
      screen.getByRole('button', { name: '登录' }).click()
    })

    expect(screen.getByTestId('token').textContent).toBe('jwt-new')
    expect(await screen.findByText('量潮同学')).toBeTruthy()
  })

  it('登录失败（凭证错误）：状态不变，错误留给调用方', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse(401, { error: 'invalid_grant' }))
    renderWith(new MemoryStorage())

    await act(async () => {
      screen.getByRole('button', { name: '登录' }).click()
    })

    expect(screen.getByTestId('token').textContent).toBe('none')
  })

  it('退出登录：清 token 与账号信息', async () => {
    const storage = new MemoryStorage()
    storage.setItem('tok', 'jwt-1')
    const client = new AuthClient({ baseUrl: BASE, storage, storageKey: 'tok' })
    vi.mocked(fetch).mockResolvedValue(jsonResponse(200, USERINFO))

    render(
      <AuthProvider client={client}>
        <Probe />
      </AuthProvider>,
    )
    await screen.findByText('量潮同学')

    await act(async () => {
      screen.getByRole('button', { name: '退出' }).click()
    })

    expect(screen.getByTestId('token').textContent).toBe('none')
    expect(screen.getByTestId('nickname').textContent).toBe('none')
    expect(storage.getItem('tok')).toBeNull()
  })
})

describe('AuthProvider 注册', () => {
  it('注册成功：写 token 并进登录态，随后拉到账号信息', async () => {
    const storage = new MemoryStorage()
    vi.mocked(fetch)
      .mockResolvedValueOnce(jsonResponse(200, { access_token: 'reg-token' }))
      .mockResolvedValueOnce(jsonResponse(200, USERINFO))

    renderWith(storage)
    await act(async () => {
      screen.getByRole('button', { name: '注册' }).click()
    })

    await waitFor(() => expect(screen.getByTestId('token').textContent).toBe('reg-token'))
    expect(storage.getItem('quanttide-auth-jwt')).toBe('reg-token')
    expect(await screen.findByText('量潮同学')).toBeTruthy()
  })

  it('用户名被占用：错误抛给调用方，状态不变', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse(409, { error_description: 'username already registered' }),
    )
    renderWith(new MemoryStorage())

    await act(async () => {
      screen.getByRole('button', { name: '注册' }).click()
    })

    expect(screen.getByTestId('token').textContent).toBe('none')
  })
})

describe('useAuth', () => {
  it('不在 AuthProvider 内使用：明确报错', () => {
    const err = vi.spyOn(console, 'error').mockImplementation(() => {})
    expect(() => render(<Probe />)).toThrow('useAuth 必须在 AuthProvider 内使用')
    err.mockRestore()
  })
})
