import { useTitle } from '../lib/useTitle'
import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Modal } from '../components/Modal'
import { useAlbums, useCreateAlbum } from '../lib/albums'
import { relativeTime } from '../lib/format'

export function Albums() {
  useTitle('Albums')
  const { data: albums, isPending } = useAlbums()
  const [creating, setCreating] = useState(false)

  return (
    <section className="mx-auto max-w-7xl px-4 py-12 sm:px-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="font-display text-3xl tracking-tight sm:text-4xl">Albums</h1>
          <p className="mt-1 text-sm text-muted">
            Your picks from any folder. Albums point to the photos in Drive; nothing is copied.
          </p>
        </div>
        <button
          onClick={() => setCreating(true)}
          className="h-9 rounded-full bg-accent px-4 text-sm font-medium text-accent-contrast"
        >
          New album
        </button>
      </div>

      {isPending ? (
        <div className="mt-6 grid grid-cols-2 gap-3 sm:mt-10 sm:grid-cols-3 sm:gap-5 lg:grid-cols-4">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="aspect-[4/3] animate-pulse rounded-xl bg-surface-2" />
          ))}
        </div>
      ) : !albums?.length ? (
        <div className="mt-10 rounded-2xl border border-dashed border-border bg-surface/50 px-6 py-20 text-center">
          <p className="font-display text-2xl">No albums yet</p>
          <p className="mx-auto mt-2 max-w-md text-sm text-muted">
            Open a folder, select photos and choose <span className="text-text">Add to album</span>, or create an empty
            album now and fill it later.
          </p>
        </div>
      ) : (
        <div className="mt-6 grid grid-cols-2 gap-x-3 gap-y-6 sm:mt-10 sm:grid-cols-3 sm:gap-x-5 sm:gap-y-8 lg:grid-cols-4">
          {albums.map((a) => (
            <Link key={a.id} to={`/albums/${a.id}`} className="group">
              <div className="relative aspect-[4/3] overflow-hidden rounded-xl bg-surface-2">
                {a.coverFileId ? (
                  <img
                    src={`/api/media/${a.coverFileId}/thumb/grid`}
                    alt=""
                    loading="lazy"
                    className="h-full w-full object-cover transition duration-500 group-hover:scale-[1.04]"
                  />
                ) : (
                  <div className="flex h-full items-center justify-center text-xs text-muted">Empty</div>
                )}
                {a.activeLinks > 0 && (
                  <span className="absolute top-2 left-2 rounded-full bg-black/55 px-2 py-0.5 text-[11px] font-medium text-white backdrop-blur-sm">
                    Shared · {a.activeLinks} {a.activeLinks === 1 ? 'link' : 'links'}
                  </span>
                )}
              </div>
              <p className="mt-2 truncate font-medium">{a.title}</p>
              <p className="text-xs text-muted">
                {a.itemCount} {a.itemCount === 1 ? 'photo' : 'photos'} · updated {relativeTime(a.updatedAt)}
              </p>
            </Link>
          ))}
        </div>
      )}

      {creating && <NewAlbum onClose={() => setCreating(false)} />}
    </section>
  )
}

function NewAlbum({ onClose }: { onClose: () => void }) {
  const [title, setTitle] = useState('')
  const create = useCreateAlbum()
  const navigate = useNavigate()

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!title.trim()) return
    create.mutate({ title, ids: [] }, { onSuccess: (a) => navigate(`/albums/${a.id}`) })
  }

  return (
    <Modal title="New album" onClose={onClose}>
      <form onSubmit={submit} className="flex gap-2 p-4">
        <input
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="Album name, e.g. Best of Goa"
          maxLength={200}
          className="h-10 flex-1 rounded-lg border border-border bg-bg px-3 text-sm outline-none focus:border-accent"
        />
        <button
          type="submit"
          disabled={create.isPending || !title.trim()}
          className="h-10 rounded-lg bg-accent px-4 text-sm font-medium text-accent-contrast disabled:opacity-50"
        >
          Create
        </button>
      </form>
    </Modal>
  )
}
