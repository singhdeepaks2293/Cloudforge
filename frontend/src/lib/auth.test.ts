import { beforeEach, describe, expect, it } from 'vitest'

import { isSessionExpired, useAuth } from './auth'

const session = {
  token: 'jwt-token',
  token_type: 'Bearer',
  expires_at: '2030-01-01T00:00:00Z',
  user: {
    id: 'user-1',
    email: 'ada@example.com',
    display_name: 'Ada Lovelace',
    roles: ['student'],
    created_at: '2026-01-01T00:00:00Z',
  },
}

beforeEach(() => {
  useAuth.getState().clearSession()
  localStorage.clear()
})

describe('auth store', () => {
  it('stores and clears a session', () => {
    useAuth.getState().setSession(session)

    expect(useAuth.getState().token).toBe('jwt-token')
    expect(useAuth.getState().user?.email).toBe('ada@example.com')
    expect(localStorage.getItem('cloudforge.session')).toContain('jwt-token')

    useAuth.getState().clearSession()

    expect(useAuth.getState().token).toBeNull()
    expect(useAuth.getState().user).toBeNull()
  })

  it('treats missing, malformed and past expiries as expired', () => {
    expect(isSessionExpired(null)).toBe(true)
    expect(isSessionExpired('')).toBe(true)
    expect(isSessionExpired('not-a-date')).toBe(true)
    expect(isSessionExpired('2000-01-01T00:00:00Z')).toBe(true)
    expect(isSessionExpired('2999-01-01T00:00:00Z')).toBe(false)
  })
})
