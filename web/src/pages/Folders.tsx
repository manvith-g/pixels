import { useTitle } from '../lib/useTitle'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { signInUrl, useMe } from '../lib/auth'
import { relativeTime, statusLabel } from '../lib/format'
import { useRemoveSource, useRenameSource, useSources, type Source } from '../lib/sources'

/** Saved Drive folders: everything you've pasted, kept until you remove it. */
export function Folders() {
  useTitle('Folders')
  const { data: sources, isPending } = useSources()
  const { data: user } = useMe()
  const [query, setQuery] = useState('')

  const q = query.trim().toLowerCase()
  const shown = (sources ?? []).filter((s) => !q || s.title.toLowerCase().includes(q))

  return (
    <section className="mx-auto max-w-7xl px-4 py-12 sm:px-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="font-display text-3xl tracking-tight sm:text-4xl">Folders</h1>
          <p className="mt-1 text-sm text-muted">
            Drive folders you’ve opened. They stay here until you remove them. Drive is never changed.
          </p>
        </div>
        <div className="flex items-center gap-2">
          {(sources?.length ?? 0) > 6 && (
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search folders"
              aria-label="Search folders"
              className="h-9 w-48 rounded-full border border-border bg-surface px-4 text-sm outline-none focus:border-accent"
            />
          )}
          <Link to="/" className="h-9 rounded-full bg-accent px-4 text-sm leading-9 font-medium text-accent-contrast">
            Add folder
          </Link>
        </div>
      </div>

      {user?.isGuest && (sources?.length ?? 0) > 0 && (
        <div className="mt-6 flex flex-wrap items-center gap-3 rounded-xl border border-border bg-surface px-4 py-3 text-sm">
          <span>You’re browsing as a guest. Sign in to keep these folders on any device.</span>
          <a href={signInUrl('/folders')} className="font-medium text-accent hover:underline">
            Sign in with Google
          </a>
        </div>
      )}

      {isPending ? (
        <div className="mt-6 grid gap-5 sm:mt-10 sm:grid-cols-2 lg:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-72 animate-pulse rounded-2xl bg-surface-2" />
          ))}
        </div>
      ) : !sources?.length ? (
        <div className="mt-10 rounded-2xl border border-dashed border-border bg-surface/50 px-6 py-20 text-center">
          <p className="font-display text-2xl">No folders yet</p>
          <p className="mt-2 text-sm text-muted">Paste a Google Drive folder link to turn it into a gallery.</p>
          <Link
            to="/"
            className="mt-6 inline-block rounded-xl bg-accent px-5 py-2.5 text-sm font-medium text-accent-contrast"
          >
            Paste a folder link
          </Link>
        </div>
      ) : shown.length === 0 ? (
        <p className="mt-10 text-sm text-muted">No folders match “{query}”.</p>
      ) : (
        <div className="mt-6 grid gap-5 sm:mt-10 sm:grid-cols-2 lg:grid-cols-3">
          {shown.map((s) => (
            <FolderCard key={s.id} source={s} />
          ))}
        </div>
      )}
    </section>
  )
}

function FolderCard({ source: s }: { source: Source }) {
  const rename = useRenameSource()
  const remove = useRemoveSource()
  const [editing, setEditing] = useState(false)
  const [title, setTitle] = useState(s.title)
  const [confirming, setConfirming] = useState(false)
  const [copied, setCopied] = useState(false)

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(s.link)
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    } catch {
      window.prompt('Copy this Drive link', s.link)
    }
  }

  return (
    <div className="group relative overflow-hidden rounded-2xl border border-border bg-surface transition hover:border-text/20 hover:shadow-lg">
      <Link to={`/f/${s.id}`} className="block aspect-[16/10] overflow-hidden bg-surface-2" tabIndex={-1}>
        {s.coverFileId ? (
          <img
            src={`/api/media/${s.coverFileId}/thumb/grid`}
            alt=""
            loading="lazy"
            className="h-full w-full object-cover transition duration-500 group-hover:scale-[1.03]"
          />
        ) : (
          <div className="flex h-full items-center justify-center text-sm text-muted">{statusLabel(s.status)}</div>
        )}
      </Link>

      <div className="p-4">
        <div className="flex items-start gap-2">
          {editing ? (
            <form
              className="min-w-0 flex-1"
              onSubmit={(e) => {
                e.preventDefault()
                rename.mutate({ id: s.id, title }, { onSuccess: () => setEditing(false) })
              }}
            >
              <input
                autoFocus
                value={title}
                maxLength={200}
                onChange={(e) => setTitle(e.target.value)}
                onKeyDown={(e) => e.key === 'Escape' && setEditing(false)}
                onBlur={() => setEditing(false)}
                className="w-full rounded-lg border border-accent bg-bg px-2 py-0.5 font-display text-xl outline-none"
              />
            </form>
          ) : (
            <Link to={`/f/${s.id}`} className="min-w-0 flex-1">
              <h2 className="truncate font-display text-xl">{s.title}</h2>
            </Link>
          )}
          <span
            className="mt-1 shrink-0 rounded-full bg-surface-2 px-2 py-0.5 text-[11px] text-muted"
            title={s.accessMode === 'oauth' ? 'Read with your Google account' : 'Shared as “anyone with the link”'}
          >
            {s.accessMode === 'oauth' ? '🔒 Private' : '🌐 Public link'}
          </span>
        </div>

        <p className="mt-1 text-sm text-muted">
          {s.itemCount.toLocaleString()} photos & videos
          {s.status !== 'ready' && ` · ${statusLabel(s.status)}`}
        </p>
        <p className="mt-0.5 text-xs text-muted">
          Added {relativeTime(s.createdAt)}
          {s.lastSyncedAt && ` · updated ${relativeTime(s.lastSyncedAt)}`}
        </p>

        <div className="mt-3 flex items-center gap-2 rounded-lg bg-bg px-2 py-1.5">
          <span className="min-w-0 flex-1 truncate font-mono text-[11px] text-muted" title={s.link}>
            {s.link}
          </span>
          <button onClick={copyLink} className="shrink-0 text-xs font-medium hover:text-accent">
            {copied ? 'Copied ✓' : 'Copy'}
          </button>
          <a
            href={s.link}
            target="_blank"
            rel="noreferrer noopener"
            className="shrink-0 text-xs font-medium hover:text-accent"
          >
            Open in Drive ↗
          </a>
        </div>

        <div className="mt-3 flex gap-3 text-xs">
          {confirming ? (
            <>
              <span className="text-muted">Remove from Pixels? Drive isn’t touched.</span>
              <button onClick={() => remove.mutate(s.id)} className="font-medium text-accent">
                Remove
              </button>
              <button onClick={() => setConfirming(false)} className="text-muted hover:text-text">
                Cancel
              </button>
            </>
          ) : (
            <>
              <button
                onClick={() => {
                  setTitle(s.title)
                  setEditing(true)
                }}
                className="text-muted hover:text-text"
              >
                Rename
              </button>
              <button onClick={() => setConfirming(true)} className="text-muted hover:text-text">
                Remove
              </button>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
