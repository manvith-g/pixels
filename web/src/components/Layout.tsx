import { Link, NavLink, Outlet, useSearchParams } from 'react-router-dom'
import { authErrorMessages } from '../lib/auth'
import { useTheme, type ThemeChoice } from '../lib/theme'
import { GuestBanner } from './GuestBanner'
import { UserMenu } from './UserMenu'

const order: ThemeChoice[] = ['system', 'light', 'dark']
const label: Record<ThemeChoice, string> = { system: 'Auto', light: 'Light', dark: 'Dark' }

const nav = [
  { to: '/folders', label: 'Folders', icon: IconFolder },
  { to: '/albums', label: 'Albums', icon: IconAlbum },
  { to: '/links', label: 'Shared links', short: 'Links', icon: IconLink },
]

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
      <header className="sticky top-0 z-20 border-b border-border/60 bg-bg/80 pt-[env(safe-area-inset-top)] backdrop-blur">
        <div className="mx-auto flex h-14 max-w-7xl items-center gap-3 px-4 sm:gap-6 sm:px-6">
          <Link to="/" className="font-display text-2xl leading-none tracking-tight">
            Pixels
          </Link>
          {/* Desktop navigation; phones use the bottom tab bar. */}
          <nav className="hidden gap-2 text-sm text-muted sm:flex">
            {nav.map((n) => (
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
          <div className="ml-auto flex items-center gap-2 sm:gap-3">
            <button
              onClick={() => setTheme(next)}
              className="flex h-8 items-center gap-1.5 rounded-full border border-border px-2.5 text-xs text-muted hover:text-text sm:px-3"
              title={`Theme: ${label[theme]} (switch to ${label[next]})`}
              aria-label={`Theme: ${label[theme]}. Switch to ${label[next]}`}
            >
              <ThemeIcon theme={theme} />
              <span className="hidden sm:inline">{label[theme]}</span>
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

      {/* Bottom padding on phones keeps content clear of the tab bar. */}
      <main className="flex-1 pb-[calc(4rem+env(safe-area-inset-bottom))] sm:pb-0">
        <Outlet />
      </main>

      <nav
        className="fixed inset-x-0 bottom-0 z-30 border-t border-border/60 bg-bg/90 pb-[env(safe-area-inset-bottom)] backdrop-blur sm:hidden"
        aria-label="Main"
      >
        <div className="grid h-16 grid-cols-4">
          <TabLink to="/" end label="Home" icon={IconHome} />
          {nav.map((n) => (
            <TabLink key={n.to} to={n.to} label={n.short ?? n.label} icon={n.icon} />
          ))}
        </div>
      </nav>
    </div>
  )
}

function TabLink({ to, label, icon: Icon, end }: { to: string; label: string; icon: () => React.ReactNode; end?: boolean }) {
  return (
    <NavLink
      to={to}
      end={end}
      className={({ isActive }) =>
        `flex flex-col items-center justify-center gap-1 text-[11px] transition ${
          isActive ? 'text-accent' : 'text-muted active:text-text'
        }`
      }
    >
      <Icon />
      {label}
    </NavLink>
  )
}

function Svg({ children }: { children: React.ReactNode }) {
  return (
    <svg
      viewBox="0 0 24 24"
      className="h-[22px] w-[22px]"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.75"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden
    >
      {children}
    </svg>
  )
}

function IconHome() {
  return (
    <Svg>
      <path d="m3 10 9-7 9 7v10a1 1 0 0 1-1 1h-5v-7H9v7H4a1 1 0 0 1-1-1V10Z" />
    </Svg>
  )
}
function IconFolder() {
  return (
    <Svg>
      <path d="M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2.5h8.5A1.5 1.5 0 0 1 21 9v9.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5v-12Z" />
    </Svg>
  )
}
function IconAlbum() {
  return (
    <Svg>
      <rect x="3" y="3" width="18" height="18" rx="2" />
      <circle cx="9" cy="9" r="2" />
      <path d="m21 15-5-5L5 21" />
    </Svg>
  )
}
function IconLink() {
  return (
    <Svg>
      <path d="M10 13a5 5 0 0 0 7.07 0l3-3a5 5 0 0 0-7.07-7.07l-1.5 1.5" />
      <path d="M14 11a5 5 0 0 0-7.07 0l-3 3a5 5 0 0 0 7.07 7.07l1.5-1.5" />
    </Svg>
  )
}

function ThemeIcon({ theme }: { theme: ThemeChoice }) {
  return (
    <svg viewBox="0 0 24 24" className="h-4 w-4" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden>
      {theme === 'light' ? (
        <>
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" strokeLinecap="round" />
        </>
      ) : theme === 'dark' ? (
        <path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5Z" strokeLinejoin="round" />
      ) : (
        <>
          <circle cx="12" cy="12" r="8" />
          <path d="M12 4a8 8 0 0 1 0 16Z" fill="currentColor" />
        </>
      )}
    </svg>
  )
}
