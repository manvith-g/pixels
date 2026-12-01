import { useState, type FormEvent } from 'react'
import { useAddToAlbum, useAlbums, useCreateAlbum } from '../lib/albums'
import { Modal } from './Modal'

/** Pick an album (or create one) for the selected photos. */
export function AddToAlbum({
  ids,
  onClose,
  onDone,
}: {
  ids: string[]
  onClose: () => void
  onDone: (message: string, albumId: string) => void
}) {
  const albums = useAlbums()
  const create = useCreateAlbum()
  const add = useAddToAlbum()
  const [title, setTitle] = useState('')
  const busy = create.isPending || add.isPending
  const n = ids.length
  const photos = `${n} ${n === 1 ? 'photo' : 'photos'}`

  function createNew(e: FormEvent) {
    e.preventDefault()
    if (!title.trim()) return
    create.mutate(
      { title, ids },
      { onSuccess: (a) => onDone(`Created “${a.title}” with ${photos}`, a.id) },
    )
  }

  return (
    <Modal title={`Add ${photos} to an album`} onClose={onClose}>
      <form onSubmit={createNew} className="flex gap-2 border-b border-border p-4">
        <input
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="New album name, e.g. Best of Goa"
          maxLength={200}
          className="h-10 flex-1 rounded-lg border border-border bg-bg px-3 text-sm outline-none focus:border-accent"
        />
        <button
          type="submit"
          disabled={busy || !title.trim()}
          className="h-10 rounded-lg bg-accent px-4 text-sm font-medium text-accent-contrast disabled:opacity-50"
        >
          Create
        </button>
      </form>

      <div className="max-h-72 overflow-y-auto p-2">
        {albums.isPending ? (
          <p className="p-3 text-sm text-muted">Loading albums…</p>
        ) : !albums.data?.length ? (
          <p className="p-3 text-sm text-muted">No albums yet. Name one above to create it.</p>
        ) : (
          albums.data.map((a) => (
            <button
              key={a.id}
              disabled={busy}
              onClick={() =>
                add.mutate(
                  { albumId: a.id, ids },
                  {
                    onSuccess: (r) =>
                      onDone(
                        r.added === 0
                          ? `Already in “${a.title}”`
                          : `Added ${r.added} ${r.added === 1 ? 'photo' : 'photos'} to “${a.title}”`,
                        a.id,
                      ),
                  },
                )
              }
              className="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left hover:bg-surface-2 disabled:opacity-50"
            >
              <span className="h-10 w-10 shrink-0 overflow-hidden rounded-md bg-surface-2">
                {a.coverFileId && (
                  <img src={`/api/media/${a.coverFileId}/thumb/grid`} alt="" className="h-full w-full object-cover" />
                )}
              </span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium">{a.title}</span>
                <span className="text-xs text-muted">{a.itemCount} photos</span>
              </span>
            </button>
          ))
        )}
      </div>
      {(create.error || add.error) && (
        <p className="border-t border-border px-4 py-2 text-sm text-muted">Something went wrong. Please try again.</p>
      )}
    </Modal>
  )
}
