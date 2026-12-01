import { useState } from 'react'
import { signInUrl, useMe } from '../lib/auth'
import { useSources } from '../lib/sources'

const KEY = 'pv_guest_banner_dismissed'

/** A slim reminder for guests who opened folders without signing in. */
export function GuestBanner() {
  const { data: user } = useMe()
  const { data: sources } = useSources()
  const [dismissed, setDismissed] = useState(() => {
    try {
      return sessionStorage.getItem(KEY) === '1'
    } catch {
      return false
    }
  })

  if (dismissed || !user?.isGuest || !sources?.length) return null

  function dismiss() {
    setDismissed(true)
    try {
      sessionStorage.setItem(KEY, '1')
    } catch {
      // storage blocked: hide for this page view only
    }
  }

  return (
    <div className="border-b border-border/60 bg-surface">
      <div className="mx-auto flex max-w-7xl items-center gap-3 px-4 py-2 text-[13px] sm:px-6">
        <span className="text-muted">
          You’re browsing as a guest. <span className="hidden sm:inline">Your folders and albums live only in this browser.</span>
        </span>
        <a
          href={signInUrl()}
          className="shrink-0 rounded-full bg-accent px-3 py-0.5 font-medium text-accent-contrast hover:brightness-110"
        >
          Sign in to save
        </a>
        <button onClick={dismiss} className="ml-auto shrink-0 text-muted hover:text-text" aria-label="Dismiss">
          ✕
        </button>
      </div>
    </div>
  )
}
