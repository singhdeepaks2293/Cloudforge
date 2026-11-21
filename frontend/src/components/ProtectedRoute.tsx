import { useEffect } from 'react'
import { Navigate, Outlet, useLocation } from 'react-router-dom'

import { isSessionExpired, useAuth } from '../lib/auth'

export function ProtectedRoute() {
  const token = useAuth((state) => state.token)
  const expiresAt = useAuth((state) => state.expiresAt)
  const clearSession = useAuth((state) => state.clearSession)
  const location = useLocation()

  const expired = Boolean(token) && isSessionExpired(expiresAt)

  useEffect(() => {
    if (expired) {
      clearSession()
    }
  }, [expired, clearSession])

  if (!token || expired) {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />
  }
  return <Outlet />
}
