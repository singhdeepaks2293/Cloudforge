import { LayoutDashboard, LogOut, ServerCog } from 'lucide-react'
import { NavLink, Outlet, useNavigate } from 'react-router-dom'

import { useAuth } from '../lib/auth'
import { Brand } from '../components/Brand'

const navigation = [
  { to: '/', label: 'Dashboard', icon: LayoutDashboard, end: true },
  { to: '/system', label: 'System status', icon: ServerCog, end: false },
]

function navClass({ isActive }: { isActive: boolean }) {
  return `nav-link ${isActive ? 'nav-link-active' : ''}`
}

export function AppLayout() {
  const user = useAuth((state) => state.user)
  const clearSession = useAuth((state) => state.clearSession)
  const navigate = useNavigate()

  function signOut() {
    clearSession()
    navigate('/login', { replace: true })
  }

  const initials = (user?.display_name ?? user?.email ?? 'CF')
    .split(/\s+/)
    .map((part) => part.charAt(0))
    .join('')
    .slice(0, 2)
    .toUpperCase()

  return (
    <div className="min-h-screen md:flex">
      <aside className="hidden border-r border-edge bg-panel/50 p-4 md:flex md:w-64 md:flex-col">
        <div className="px-2 py-2">
          <Brand />
        </div>
        <nav className="mt-6 flex-1 space-y-1" aria-label="Primary">
          {navigation.map(({ to, label, icon: Icon, end }) => (
            <NavLink key={to} to={to} end={end} className={navClass}>
              <Icon className="size-4" aria-hidden="true" />
              {label}
            </NavLink>
          ))}
        </nav>
        <div className="mt-4 rounded-xl border border-edge bg-panel-strong p-3">
          <div className="flex items-center gap-3">
            <span className="grid size-9 shrink-0 place-items-center rounded-full border border-accent/30 bg-accent/10 text-xs font-bold text-accent">
              {initials}
            </span>
            <div className="min-w-0">
              <p className="truncate text-sm font-medium text-slate-100">
                {user?.display_name ?? 'Signed in'}
              </p>
              <p className="truncate text-xs text-muted">{user?.email}</p>
            </div>
          </div>
          <button type="button" onClick={signOut} className="btn-ghost mt-3 w-full text-xs">
            <LogOut className="size-3.5" aria-hidden="true" />
            Sign out
          </button>
        </div>
      </aside>

      <div className="flex min-h-screen min-w-0 flex-1 flex-col">
        <header className="border-b border-edge bg-panel/60 px-4 py-3 md:hidden">
          <div className="flex items-center justify-between gap-3">
            <Brand subtitle={false} />
            <button type="button" onClick={signOut} className="btn-ghost text-xs">
              <LogOut className="size-3.5" aria-hidden="true" />
              Sign out
            </button>
          </div>
          <nav className="mt-3 flex gap-2" aria-label="Primary">
            {navigation.map(({ to, label, icon: Icon, end }) => (
              <NavLink key={to} to={to} end={end} className={navClass}>
                <Icon className="size-4" aria-hidden="true" />
                {label}
              </NavLink>
            ))}
          </nav>
        </header>

        <main className="mx-auto w-full max-w-7xl flex-1 px-4 py-6 sm:px-6 lg:px-8">
          <Outlet />
        </main>

        <footer className="border-t border-edge px-4 py-4 text-center text-xs text-muted">
          CloudForge milestone 1 — control plane, engine and dashboard
        </footer>
      </div>
    </div>
  )
}
