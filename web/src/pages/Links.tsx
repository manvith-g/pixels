import { useTitle } from '../lib/useTitle'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { shareUrl, useAllShares, useRevokeShare, useUpdateShare, type ShareWithAlbum } from '../lib/albums'
import { relativeTime } from '../lib/format'

const expiryOptions = [
  { days: -1, label: 'Keep current' },
  { days: 0, label: 'Never' },
  { days: 1, label: '1 day' },
  { days: 7, label: '7 days' },
  { days: 30, label: '30 days' },
]

/** Every share link in one place, to copy, adjust or turn off. */
export function Links() {
  useTitle('Shared links')
  const [showAll, setShowAll] = useState(false)
  const shares = useAllShares(showAll)

  return (
    <section className="mx-auto max-w-5xl px-4 py-12 sm:px-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="font-display text-3xl tracking-tight sm:text-4xl">Shared links</h1>
          <p className="mt-1 text-sm text-muted">
            Anyone with an active link can view that album. Turn a link off and it stops working immediately.
          </p>
        </div>
        <div className="flex h-8 rounded-full border border-border bg-surface p-0.5 text-sm">
          {[
            { v: false, label: 'Active' },
            { v: true, label: 'All' },
          ].map((o) => (
            <button
              key={o.label}
              onClick={() => setShowAll(o.v)}
              aria-pressed={showAll === o.v}
              className={`rounded-full px-3 ${showAll === o.v ? 'bg-text text-bg' : 'text-muted hover:text-text'}`}
            >
              {o.label}
            </button>
          ))}
        </div>
      </div>

      {shares.isPending ? (
        <div className="mt-10 space-y-3">
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-24 animate-pulse rounded-xl bg-surface-2" />
          ))}
        </div>
      ) : !shares.data?.length ? (
        <div className="mt-10 rounded-2xl border border-dashed border-border bg-surface/50 px-6 py-16 text-center">
          <p className="font-display text-2xl">{showAll ? 'No links yet' : 'No active links'}</p>
          <p className="mt-2 text-sm text-muted">
            Open an album and click <span className="text-text">Share</span> to create one.
          </p>
          <Link to="/albums" className="mt-4 inline-block text-sm text-accent hover:underline">
            Go to albums
          </Link>
        </div>
      ) : (
        <ul className="mt-8 space-y-3">
          {shares.data.map((s) => (
            <LinkRow key={s.id} share={s} />
          ))}
        </ul>
      )}
    </section>
  )
}

function LinkRow({ share: s }: { share: ShareWithAlbum }) {
  const update = useUpdateShare(s.albumId)
  const revoke = useRevokeShare(s.albumId)
  const [copied, setCopied] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const url = shareUrl(s.token)

  const status = s.active
    ? { dot: 'bg-emerald-500', label: 'Active' }
    : s.revokedAt
      ? { dot: 'bg-border', label: 'Turned off' }
      : { dot: 'bg-amber-500', label: 'Expired' }

  async function copy() {
    try {
      await navigator.clipboard.writeText(url)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      window.prompt('Copy this link', url)
    }
  }

  return (
    <li
      className={`flex flex-col gap-3 rounded-xl border border-border bg-surface p-3 sm:flex-row sm:items-center ${
        s.active ? '' : 'opacity-60'
      }`}
    >
      <Link to={`/albums/${s.albumId}`} className="flex min-w-0 items-center gap-3 sm:w-64">
        <span className="h-14 w-14 shrink-0 overflow-hidden rounded-lg bg-surface-2">
          {s.albumCoverFileId && (
            <img src={`/api/media/${s.albumCoverFileId}/thumb/grid`} alt="" className="h-full w-full object-cover" />
          )}
        </span>
        <span className="min-w-0">
          <span className="block truncate font-medium">{s.albumTitle}</span>
          <span className="text-xs text-muted">{s.albumPhotos} photos</span>
        </span>
      </Link>

      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2 text-xs">
          <span className={`h-2 w-2 shrink-0 rounded-full ${status.dot}`} />
          <span className="font-medium">{status.label}</span>
          <span className="truncate font-mono text-muted" title={url}>
            …/s/{s.token.slice(0, 8)}
          </span>
        </div>
        <div className="mt-1 flex flex-wrap gap-x-3 text-xs text-muted">
          <span>
            {s.viewCount} {s.viewCount === 1 ? 'view' : 'views'}
          </span>
          <span>Created {relativeTime(s.createdAt)}</span>
          {s.active && <span>{s.expiresAt ? `Expires ${relativeTime(s.expiresAt)}` : 'Never expires'}</span>}
          {!s.active && s.revokedAt && <span>Turned off {relativeTime(s.revokedAt)}</span>}
        </div>
      </div>

      {s.active && (
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <label className="flex items-center gap-1.5 text-muted" title="Let viewers download originals">
            <input
              type="checkbox"
              checked={s.allowDownload}
              onChange={(e) => update.mutate({ id: s.id, allowDownload: e.target.checked })}
            />
            Downloads
          </label>
          <select
            value={-1}
            onChange={(e) => {
              const days = Number(e.target.value)
              if (days >= 0) update.mutate({ id: s.id, expiresInDays: days })
            }}
            className="h-7 rounded-md border border-border bg-bg px-1"
            aria-label="Change expiry"
            title="Change expiry"
          >
            {expiryOptions.map((o) => (
              <option key={o.days} value={o.days}>
                {o.days === -1 ? 'Expiry…' : o.label}
              </option>
            ))}
          </select>
          <button onClick={copy} className="h-7 rounded-md bg-text px-2.5 font-medium text-bg">
            {copied ? 'Copied ✓' : 'Copy'}
          </button>
          {confirm ? (
            <span className="flex items-center gap-1.5">
              <button onClick={() => revoke.mutate(s.id)} className="font-medium text-accent">
                Turn off
              </button>
              <button onClick={() => setConfirm(false)} className="text-muted hover:text-text">
                Cancel
              </button>
            </span>
          ) : (
            <button onClick={() => setConfirm(true)} className="h-7 px-1 text-muted hover:text-text">
              Turn off…
            </button>
          )}
        </div>
      )}
    </li>
  )
}
