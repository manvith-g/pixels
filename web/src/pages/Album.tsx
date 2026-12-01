import { useCallback, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ErrorBoundary } from '../components/ErrorBoundary'
import { SelectionBar } from '../components/FolderToolbar'
import { JustifiedGallery } from '../components/JustifiedGallery'
import { Rearrange } from '../components/Rearrange'
import { ShareDialog } from '../components/ShareDialog'
import { Viewer } from '../components/Viewer'
import {
  downloadAlbum,
  useAlbum,
  useAlbumFavorite,
  useDeleteAlbum,
  useRemoveFromAlbum,
  useRenameAlbum,
  useSetCover,
  useSetOrder,
  useSetSortMode,
} from '../lib/albums'
import { ApiError, api } from '../lib/api'
import { groupByDay, type Day } from '../lib/layout'
import type { Item } from '../lib/sources'
import { useSelection } from '../lib/useSelection'
import { useTitle } from '../lib/useTitle'
import { useViewer } from '../lib/useViewer'
import { SkeletonGrid } from './Folder'

export function Album() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const album = useAlbum(id)
  const rename = useRenameAlbum(id)
  const remove = useRemoveFromAlbum(id)
  const del = useDeleteAlbum()
  const setCover = useSetCover(id)
  const setOrder = useSetOrder(id)
  const setSortMode = useSetSortMode(id)
  const [editing, setEditing] = useState(false)
  const [title, setTitle] = useState('')
  const [sharing, setSharing] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [rearranging, setRearranging] = useState(false)

  useTitle(album.data?.album.title)
  const a = album.data?.album
  const custom = a?.sortMode === 'custom'
  const items = useMemo(() => album.data?.items ?? [], [album.data])
  // Date order groups by day; a custom order is one continuous sequence.
  const days = useMemo<Day[]>(
    () => (custom ? [{ key: 'custom', label: '', items }] : groupByDay(items)),
    [custom, items],
  )
  const viewer = useViewer(items)
  const sel = useSelection(items, viewer.index < 0 && !sharing && !rearranging)

  const { mutate: favorite } = useAlbumFavorite(id)
  const toggleFavorite = useCallback((it: Item) => favorite({ id: it.id, on: !it.favorite }), [favorite])

  if (album.error) {
    const notFound = album.error instanceof ApiError && (album.error.status === 404 || album.error.status === 401)
    return (
      <div className="px-6 py-24 text-center">
        <p className="font-display text-3xl">{notFound ? 'Album not found' : 'Couldn’t load this album'}</p>
        <Link to="/albums" className="mt-4 inline-block text-accent hover:underline">
          Back to albums
        </Link>
      </div>
    )
  }

  const ids = [...sel.selected]
  const orderError = setOrder.error instanceof ApiError ? setOrder.error.message : setOrder.error ? 'Couldn’t save the order.' : null

  return (
    <section className="mx-auto max-w-[1600px] px-4 pb-24 sm:px-6">
      <header className="flex flex-wrap items-end gap-x-4 gap-y-3 sm:gap-x-6 pt-5 sm:pt-10 pb-6">
        <div className="min-w-0">
          <Link to="/albums" className="text-sm text-muted hover:text-text">
            ← Albums
          </Link>
          {editing ? (
            <form
              onSubmit={(e) => {
                e.preventDefault()
                rename.mutate(title, { onSuccess: () => setEditing(false) })
              }}
            >
              <input
                autoFocus
                value={title}
                maxLength={200}
                onChange={(e) => setTitle(e.target.value)}
                onBlur={() => setEditing(false)}
                onKeyDown={(e) => e.key === 'Escape' && setEditing(false)}
                className="mt-1 w-full rounded-lg border border-accent bg-bg px-2 font-display text-3xl outline-none sm:text-5xl"
              />
            </form>
          ) : (
            <h1
              className="mt-1 cursor-text truncate font-display text-3xl tracking-tight sm:text-5xl"
              title="Click to rename"
              onClick={() => {
                if (!a) return
                setTitle(a.title)
                setEditing(true)
              }}
            >
              {a?.title ?? ' '}
            </h1>
          )}
          <p className="mt-1 text-sm text-muted">
            {a ? `${a.itemCount} ${a.itemCount === 1 ? 'photo' : 'photos'}` : ' '}
            {a && a.activeLinks > 0 && ` · shared with ${a.activeLinks === 1 ? 'a link' : `${a.activeLinks} links`}`}
          </p>
        </div>

        {!rearranging && (
          <div className="flex w-full flex-wrap items-center gap-2 text-sm sm:ml-auto sm:w-auto">
            {items.length > 1 && (
              <div className="flex h-9 items-center rounded-full border border-border bg-surface p-0.5">
                {(
                  [
                    { mode: 'date', label: 'By date' },
                    { mode: 'custom', label: 'Custom' },
                  ] as const
                ).map((o) => (
                  <button
                    key={o.mode}
                    onClick={() => a?.sortMode !== o.mode && setSortMode.mutate(o.mode)}
                    aria-pressed={a?.sortMode === o.mode}
                    className={`h-8 rounded-full px-3 ${
                      a?.sortMode === o.mode ? 'bg-text text-bg' : 'text-muted hover:text-text'
                    }`}
                  >
                    {o.label}
                  </button>
                ))}
              </div>
            )}
            {items.length > 1 && (
              <button
                onClick={() => {
                  sel.clear()
                  setOrder.reset()
                  setRearranging(true)
                }}
                className="h-9 rounded-full border border-border bg-surface px-4 hover:border-text/30"
              >
                Rearrange
              </button>
            )}
            <button
              onClick={() => setSharing(true)}
              disabled={!a}
              className="h-9 rounded-full bg-accent px-4 font-medium text-accent-contrast hover:brightness-110"
            >
              Share
            </button>
            {items.length > 0 && (
              <button
                onClick={() => downloadAlbum(id)}
                className="h-9 rounded-full border border-border bg-surface px-4 hover:border-text/30"
              >
                Download
              </button>
            )}
            {confirmDelete ? (
              <span className="flex items-center gap-2 text-muted">
                Delete album? Photos stay in Drive.
                <button
                  onClick={() => del.mutate(id, { onSuccess: () => navigate('/albums') })}
                  className="font-medium text-accent"
                >
                  Delete
                </button>
                <button onClick={() => setConfirmDelete(false)} className="hover:text-text">
                  Cancel
                </button>
              </span>
            ) : (
              <button onClick={() => setConfirmDelete(true)} className="h-9 px-2 text-muted hover:text-text">
                Delete
              </button>
            )}
          </div>
        )}
      </header>

      {orderError && <p className="mb-4 text-sm text-red-500">{orderError}</p>}

      {album.isPending ? (
        <SkeletonGrid />
      ) : rearranging ? (
        <Rearrange
          items={items}
          saving={setOrder.isPending}
          onCancel={() => setRearranging(false)}
          onSave={(order) => setOrder.mutate(order, { onSuccess: () => setRearranging(false) })}
        />
      ) : items.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-border bg-surface/50 px-6 py-20 text-center">
          <p className="font-display text-2xl">This album is empty</p>
          <p className="mt-2 text-sm text-muted">
            Open a folder, select photos and choose <span className="text-text">Add to album</span>.
          </p>
        </div>
      ) : (
        <JustifiedGallery
          days={days}
          selected={sel.selected}
          onOpen={viewer.open}
          onSelect={sel.onSelect}
          onSelectMany={sel.replace}
          onFavorite={toggleFavorite}
        />
      )}

      {sel.selected.size > 0 && !rearranging && (
        <SelectionBar
          count={sel.selected.size}
          onClear={sel.clear}
          actions={[
            ...(sel.selected.size === 1
              ? [{ label: 'Set as cover', onClick: () => setCover.mutate(ids[0], { onSuccess: sel.clear }) }]
              : []),
            { label: 'Remove from album', onClick: () => remove.mutate(ids, { onSuccess: sel.clear }) },
            { label: 'Download', onClick: () => downloadSelection(ids) },
          ]}
        />
      )}

      {sharing && a && <ShareDialog albumId={id} title={a.title} onClose={() => setSharing(false)} />}

      {viewer.index >= 0 && !rearranging && (
        <ErrorBoundary onError={viewer.close} fallback={() => null}>
          <Viewer
            key={id}
            items={items}
            index={viewer.index}
            onChange={viewer.change}
            onClose={viewer.close}
            onFavorite={toggleFavorite}
          />
        </ErrorBoundary>
      )}
    </section>
  )
}

/** Zip of selected album photos (uses the generic selection download). */
async function downloadSelection(ids: string[]) {
  const { url } = await api<{ url: string }>('/downloads', { method: 'POST', body: JSON.stringify({ ids }) })
  window.location.assign(url)
}
