import { Link } from 'react-router-dom'

import { Brand } from '../components/Brand'

export function NotFoundPage() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-6 px-4 text-center">
      <Brand />
      <div>
        <p className="font-mono text-sm text-accent">404</p>
        <h1 className="mt-2 text-2xl font-semibold text-white">This route does not exist</h1>
        <p className="mt-1 text-sm text-muted">The page may have moved, or the link is wrong.</p>
      </div>
      <Link to="/" className="btn-primary">
        Back to dashboard
      </Link>
    </div>
  )
}
