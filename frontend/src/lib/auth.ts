import { create } from 'zustand'
import { persist } from 'zustand/middleware'

import type { SessionResponse, User } from './types'

interface AuthState {
  token: string | null
  user: User | null
  expiresAt: string | null
  setSession: (session: SessionResponse) => void
  clearSession: () => void
}

export const useAuth = create<AuthState>()(
  persist(
    (set) => ({
      token: null,
      user: null,
      expiresAt: null,
      setSession: (session) =>
        set({
          token: session.token,
          user: session.user,
          expiresAt: session.expires_at,
        }),
      clearSession: () => set({ token: null, user: null, expiresAt: null }),
    }),
    { name: 'cloudforge.session' },
  ),
)

export function isSessionExpired(expiresAt: string | null): boolean {
  if (!expiresAt) {
    return true
  }
  const expiry = Date.parse(expiresAt)
  return Number.isNaN(expiry) || expiry <= Date.now()
}
