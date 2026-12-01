import { Link, NavLink, Outlet, useSearchParams } from 'react-router-dom'
import { authErrorMessages } from '../lib/auth'
import { useTheme, type ThemeChoice } from '../lib/theme'
import { GuestBanner } from './GuestBanner'
import { UserMenu } from './UserMenu'

const order: ThemeChoice[] = ['system', 'light', 'dark']
const label: Record<ThemeChoice, string> = { system: 'Auto', light: 'Light', dark: 'Dark' }

export function Layout() {
  const { theme, setTheme } = useTheme()
  const next = order[(order.indexOf(theme) + 1) % order.length]
  const [params, setParams] = useSearchParams()
  const authError = params.get('auth_error')

  function dismissError() {
    params.delete('auth_error')
    setParams(params, { replace: true })
  }

  return (
    <div className="flex min-h-dvh flex-col">
      <header className="sticky top-0 z-20 border-b border-border/60 bg-bg/80 backdrop-blur">
        <div className="mx-auto flex h-14 max-w-7xl items-center gap-6 px-4 sm:px-6">
          <Link to="/" className="font-display text-2xl leading-none tracking-tight">
            Pixels
          </Link>
          <nav className="flex gap-1 overflow-x-auto text-sm text-muted sm:gap-2">
            {[
              { to: '/folders', label: 'Folders' },
              { to: '/albums', label: 'Albums' },
              { to: '/links', label: 'Shared links' },
            ].map((n) => (
              <NavLink
                key={n.to}
                to={n.to}
                className={({ isActive }) =>
                  `rounded-full px-3 py-1 whitespace-nowrap transition ${
                    isActive ? 'bg-surface-2 text-text' : 'hover:text-text'
                  }`
                }
              >
                {n.label}
              </NavLink>
            ))}
          </nav>
          <div className="ml-auto flex items-center gap-3">
            <button
              onClick={() => setTheme(next)}
              className="rounded-full border border-border px-3 py-1 text-xs text-muted hover:text-text"
              title={`Theme: ${label[theme]} (switch to ${label[next]})`}
            >
              {label[theme]}
            </button>
            <UserMenu />
          </div>
        </div>
      </header>

      <GuestBanner />

      {authError && (
        <div className="border-b border-border bg-surface-2">
          <div className="mx-auto flex max-w-7xl items-center gap-4 px-4 py-2.5 text-sm sm:px-6" role="alert">
            <span>{authErrorMessages[authError] ?? 'Sign-in failed. Please try again.'}</span>
            <button onClick={dismissError} className="ml-auto text-muted hover:text-text">
              Dismiss
            </button>
          </div>
        </div>
      )}

      <main className="flex-1">
        <Outlet />
      </main>
    </div>
  )
}
