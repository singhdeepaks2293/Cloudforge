import { afterEach, describe, expect, it, vi } from 'vitest'

import { ApiError, api } from './api'

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('api client', () => {
  it('posts credentials and returns the session', async () => {
    const session = {
      token: 'jwt-token',
      token_type: 'Bearer',
      expires_at: '2030-01-01T00:00:00Z',
      user: {
        id: 'user-1',
        email: 'ada@example.com',
        display_name: 'Ada',
        roles: ['student'],
        created_at: '2026-01-01T00:00:00Z',
      },
    }
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(session))
    vi.stubGlobal('fetch', fetchMock)

    const result = await api.login('ada@example.com', 'correct horse battery')

    expect(result.token).toBe('jwt-token')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(path).toBe('/api/v1/auth/login')
    expect(init.method).toBe('POST')
    expect(JSON.parse(init.body as string)).toEqual({
      email: 'ada@example.com',
      password: 'correct horse battery',
    })
    expect((init.headers as Record<string, string>).Authorization).toBeUndefined()
  })

  it('attaches the bearer token to authenticated calls', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({ status: 'ok', components: {}, checked_at: '2026-01-01T00:00:00Z' }),
    )
    vi.stubGlobal('fetch', fetchMock)

    await api.dashboard('secret-token')

    const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(path).toBe('/api/v1/dashboard')
    expect((init.headers as Record<string, string>).Authorization).toBe('Bearer secret-token')
  })

  it('maps an error envelope to ApiError', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse(
        {
          error: {
            code: 'INVALID_CREDENTIALS',
            message: 'Email or password is incorrect.',
            request_id: 'req-123',
          },
        },
        401,
      ),
    )
    vi.stubGlobal('fetch', fetchMock)

    const error = await api.login('ada@example.com', 'wrong').catch((caught: unknown) => caught)

    expect(error).toBeInstanceOf(ApiError)
    const apiError = error as ApiError
    expect(apiError.code).toBe('INVALID_CREDENTIALS')
    expect(apiError.status).toBe(401)
    expect(apiError.requestId).toBe('req-123')
    expect(apiError.message).toBe('Email or password is incorrect.')
  })

  it('reports an unreachable API as NETWORK_ERROR', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('fetch failed')))

    const error = await api.readyz().catch((caught: unknown) => caught)

    expect(error).toBeInstanceOf(ApiError)
    expect((error as ApiError).code).toBe('NETWORK_ERROR')
    expect((error as ApiError).status).toBe(0)
  })
})
