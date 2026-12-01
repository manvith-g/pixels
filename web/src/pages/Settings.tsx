import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { api } from '../lib/api'
import { signInUrl, useMe } from '../lib/auth'
import { useTitle } from '../lib/useTitle'

type MyData = {
  folders: number
  privateFolders: number
  photos: number
  albums: number
  activeLinks: number
  favorites: number
}

export function Settings() {
  useTitle('Settings')
  const { data: user, isPending } = useMe()
  const data = useQuery({
    queryKey: ['my-data'],
    queryFn: () => api<MyData>('/me/data'),
    enabled: !!user && !user.isGuest,
  })
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [confirmDrive, setConfirmDrive] = useState(false)
  const [deleteText, setDeleteText] = useState('')

  const disconnect = useMutation({
    mutationFn: () => api('/me/drive/disconnect', { method: 'POST', body: '{}' }),
    onSuccess: () => {
      setConfirmDrive(false)
      qc.invalidateQueries()
    },
  })
  const del = useMutation({
    mutationFn: () => api('/me', { method: 'DELETE', body: JSON.stringify({ confirm: 'DELETE' }) }),
    onSuccess: () => {
      qc.clear()
      navigate('/')
    },
  })

  if (isPending) return null
  if (!user || user.isGuest) {
    return (
      <section className="mx-auto max-w-2xl px-4 py-24 text-center">
        <p className="font-display text-3xl">Sign in to see your settings</p>
        <a href={signInUrl('/settings')} className="mt-4 inline-block text-accent hover:underline">
          Sign in with Google
        </a>
      </section>
    )
  }

  const d = data.data

  return (
    <section className="mx-auto max-w-2xl px-4 py-12 sm:px-6">
      <h1 className="font-display text-3xl tracking-tight sm:text-4xl">Settings</h1>

      <Card title="Account">
        <div className="flex items-center gap-3">
          {user.avatarUrl && (
            <img src={user.avatarUrl} alt="" referrerPolicy="no-referrer" className="h-11 w-11 rounded-full" />
          )}
          <div>
            <p className="font-medium">{user.name}</p>
            <p className="text-sm text-muted">{user.email}</p>
          </div>
        </div>
      </Card>

      <Card title="Google Drive access">
        {user.hasDriveAccess ? (
          <>
            <p className="text-sm text-muted">
              Pixels can <span className="text-text">view</span> (never change) your Drive files, which it uses to
              open folders shared privately with you
              {d ? ` (${d.privateFolders} ${d.privateFolders === 1 ? 'folder' : 'folders'})` : ''}.
            </p>
            {confirmDrive ? (
              <div className="mt-3 flex flex-wrap items-center gap-3 text-sm">
                <span>Private folders will stop updating. Public links keep working.</span>
                <button
                  onClick={() => disconnect.mutate()}
                  disabled={disconnect.isPending}
                  className="font-medium text-accent"
                >
                  {disconnect.isPending ? 'Removing…' : 'Remove access'}
                </button>
                <button onClick={() => setConfirmDrive(false)} className="text-muted hover:text-text">
                  Cancel
                </button>
              </div>
            ) : (
              <button
                onClick={() => setConfirmDrive(true)}
                className="mt-3 rounded-lg border border-border px-3 py-1.5 text-sm hover:border-text/30"
              >
                Remove Drive access
              </button>
            )}
          </>
        ) : (
          <>
            <p className="text-sm text-muted">
              Not granted. Public folder links work without it. You’ll be asked when you open a private folder.
            </p>
            <a
              href={signInUrl('/settings', true)}
              className="mt-3 inline-block rounded-lg border border-border px-3 py-1.5 text-sm hover:border-text/30"
            >
              Grant read-only Drive access
            </a>
          </>
        )}
        <p className="mt-3 text-xs text-muted">
          You can also review this at{' '}
          <a
            href="https://myaccount.google.com/permissions"
            target="_blank"
            rel="noreferrer noopener"
            className="underline"
          >
            myaccount.google.com/permissions
          </a>
          .
        </p>
      </Card>

      <Card title="Your data">
        <p className="text-sm text-muted">
          We store your folder links, each photo’s Drive ID and details, small preview images, and your albums,
          favorites and share links. Your photos themselves stay in Google Drive.
        </p>
        {d && (
          <dl className="mt-4 grid grid-cols-2 gap-3 text-sm sm:grid-cols-3">
            {[
              ['Folders', d.folders],
              ['Photos & videos', d.photos],
              ['Albums', d.albums],
              ['Active share links', d.activeLinks],
              ['Favorites', d.favorites],
            ].map(([label, n]) => (
              <div key={label} className="rounded-lg bg-bg px-3 py-2">
                <dt className="text-xs text-muted">{label}</dt>
                <dd className="text-lg font-medium">{Number(n).toLocaleString()}</dd>
              </div>
            ))}
          </dl>
        )}
      </Card>

      <Card title="Delete account" danger>
        <p className="text-sm text-muted">
          Permanently deletes your account, saved folders, albums, share links (they stop working) and favorites, and
          revokes our Google access. Preview images no one else uses are removed. Nothing in your Google Drive is
          touched. This can’t be undone.
        </p>
        <form
          className="mt-3 flex flex-wrap items-center gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            if (deleteText === 'DELETE') del.mutate()
          }}
        >
          <input
            value={deleteText}
            onChange={(e) => setDeleteText(e.target.value)}
            placeholder="Type DELETE to confirm"
            aria-label="Type DELETE to confirm"
            className="h-9 w-56 rounded-lg border border-border bg-bg px-3 text-sm outline-none focus:border-red-500"
          />
          <button
            type="submit"
            disabled={deleteText !== 'DELETE' || del.isPending}
            className="h-9 rounded-lg bg-red-600 px-4 text-sm font-medium text-white disabled:opacity-40"
          >
            {del.isPending ? 'Deleting…' : 'Delete my account'}
          </button>
        </form>
        {del.error && <p className="mt-2 text-sm text-red-500">Couldn’t delete the account. Please try again.</p>}
      </Card>
    </section>
  )
}

function Card({ title, children, danger }: { title: string; children: React.ReactNode; danger?: boolean }) {
  return (
    <div className={`mt-6 rounded-2xl border bg-surface p-5 ${danger ? 'border-red-500/30' : 'border-border'}`}>
      <h2 className={`mb-3 font-medium ${danger ? 'text-red-500' : ''}`}>{title}</h2>
      {children}
    </div>
  )
}
