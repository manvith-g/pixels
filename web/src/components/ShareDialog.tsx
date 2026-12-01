import { useState } from 'react'
import {
  shareUrl,
  useCreateShare,
  useRevokeShare,
  useShares,
  useUpdateShare,
  type Share,
} from '../lib/albums'
import { Modal } from './Modal'

const expiryOptions = [
  { days: 0, label: 'Never expires' },
  { days: 1, label: 'Expires in 1 day' },
  { days: 7, label: 'Expires in 7 days' },
  { days: 30, label: 'Expires in 30 days' },
]

/** Create, copy, configure and revoke public links for an album. */
export function ShareDialog({ albumId, title, onClose }: { albumId: string; title: string; onClose: () => void }) {
  const shares = useShares(albumId)
  const create = useCreateShare(albumId)
  const [allowDownload, setAllowDownload] = useState(true)
  const [expiresInDays, setExpiresInDays] = useState(0)

  const active = shares.data?.filter((s) => s.active) ?? []
  const inactive = shares.data?.filter((s) => !s.active) ?? []

  return (
    <Modal title={`Share “${title}”`} onClose={onClose}>
      <div className="space-y-4 p-5 text-sm">
        <p className="text-muted">
          Anyone with the link can view this album. No account needed. They never get access to your Drive.
        </p>

        {active.map((s) => (
          <ShareRow key={s.id} share={s} albumId={albumId} />
        ))}

        <div className="rounded-xl border border-dashed border-border p-3">
          <p className="mb-2 font-medium">{active.length ? 'Create another link' : 'Create a link'}</p>
          <div className="flex flex-wrap items-center gap-3">
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={allowDownload} onChange={(e) => setAllowDownload(e.target.checked)} />
              Allow downloads
            </label>
            <select
              value={expiresInDays}
              onChange={(e) => setExpiresInDays(Number(e.target.value))}
              className="h-8 rounded-lg border border-border bg-bg px-2"
            >
              {expiryOptions.map((o) => (
                <option key={o.days} value={o.days}>
                  {o.label}
                </option>
              ))}
            </select>
            <button
              onClick={() => create.mutate({ allowDownload, expiresInDays })}
              disabled={create.isPending}
              className="ml-auto h-8 rounded-lg bg-accent px-3 font-medium text-accent-contrast disabled:opacity-50"
            >
              {create.isPending ? 'Creating…' : 'Create link'}
            </button>
          </div>
        </div>

        {inactive.length > 0 && (
          <details className="text-xs text-muted">
            <summary className="cursor-pointer">
              {inactive.length} turned-off {inactive.length === 1 ? 'link' : 'links'}
            </summary>
            <ul className="mt-2 space-y-1">
              {inactive.map((s) => (
                <li key={s.id}>
                  …{s.token.slice(-6)} · {s.revokedAt ? 'turned off' : 'expired'} · {s.viewCount} views
                </li>
              ))}
            </ul>
          </details>
        )}
      </div>
    </Modal>
  )
}

function ShareRow({ share: s, albumId }: { share: Share; albumId: string }) {
  const update = useUpdateShare(albumId)
  const revoke = useRevokeShare(albumId)
  const [copied, setCopied] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const url = shareUrl(s.token)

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
    <div className="rounded-xl border border-border bg-bg p-3">
      <div className="flex items-center gap-2">
        <input
          readOnly
          value={url}
          onFocus={(e) => e.target.select()}
          className="h-9 min-w-0 flex-1 rounded-lg border border-border bg-surface px-2 font-mono text-xs"
          aria-label="Share link"
        />
        <button onClick={copy} className="h-9 rounded-lg bg-text px-3 font-medium text-bg">
          {copied ? 'Copied ✓' : 'Copy'}
        </button>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted">
        <label className="flex items-center gap-1.5">
          <input
            type="checkbox"
            checked={s.allowDownload}
            onChange={(e) => update.mutate({ id: s.id, allowDownload: e.target.checked })}
          />
          Downloads
        </label>
        <span>
          {s.expiresAt ? `Expires ${new Date(s.expiresAt).toLocaleDateString()}` : 'Never expires'}
        </span>
        <span>
          {s.viewCount} {s.viewCount === 1 ? 'view' : 'views'}
        </span>
        <span className="ml-auto">
          {confirm ? (
            <>
              <button onClick={() => revoke.mutate(s.id)} className="font-medium text-accent">
                Turn off link
              </button>{' '}
              ·{' '}
              <button onClick={() => setConfirm(false)} className="hover:text-text">
                Cancel
              </button>
            </>
          ) : (
            <button onClick={() => setConfirm(true)} className="hover:text-text">
              Turn off…
            </button>
          )}
        </span>
      </div>
    </div>
  )
}
