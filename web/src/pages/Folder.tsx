import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { AddToAlbum } from '../components/AddToAlbum'
import { ErrorBoundary } from '../components/ErrorBoundary'
import { FolderToolbar, SelectionBar } from '../components/FolderToolbar'
import { Heart, JustifiedGallery } from '../components/JustifiedGallery'
import { Toast, type ToastData } from '../components/Toast'
import { Viewer } from '../components/Viewer'
import { ApiError } from '../lib/api'
import { relativeTime } from '../lib/format'
import { groupByDay } from '../lib/layout'
import {
  defaultFilter,
  downloadZip,
  useFolders,
  useImportErrors,
  useImportProgress,
  useItems,
  useSetFavorite,
  useSetHidden,
  useSource,
  useStats,
  useSync,
  type Filter,
  type Item,
  type Progress,
} from '../lib/sources'
import { useSelection } from '../lib/useSelection'
import { useTitle } from '../lib/useTitle'
import { useViewer } from '../lib/useViewer'

const AUTO_REFRESH_AFTER_MS = 6 * 60 * 60 * 1000

export function Folder() {
  const { id = '' } = useParams()
  const source = useSource(id)
  const [reconnect, setReconnect] = useState(0)
  const progress = useImportProgress(id, reconnect)
  const [filter, setFilter] = useState<Filter>(defaultFilter)
  const items = useItems(id, filter)
  const stats = useStats(id)
  const folders = useFolders(id)
  const setFavorite = useSetFavorite(id)
  const setHidden = useSetHidden(id)
  const sync = useSync(id)
  const [addingToAlbum, setAddingToAlbum] = useState(false)
  const [toast, setToast] = useState<ToastData | null>(null)
  useTitle(source.data?.title)

  // Load every page in the background: metadata is small (~200 B/photo), and the
  // virtualized grid + viewer need the full ordered list.
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = items
  useEffect(() => {
    if (hasNextPage && !isFetchingNextPage) fetchNextPage()
  }, [hasNextPage, isFetchingNextPage, fetchNextPage])

  const all = useMemo(() => items.data?.pages.flatMap((p) => p.items) ?? [], [items.data])
  const days = useMemo(() => groupByDay(all), [all])
  const viewer = useViewer(all)
  const sel = useSelection(all, viewer.index < 0 && !addingToAlbum)

  // ---------- refresh from Drive ----------
  const awaitingResult = useRef(false)
  const { mutate: startSync } = sync
  const refresh = useCallback(
    (announce: boolean) =>
      startSync(undefined, {
        onSuccess: () => {
          awaitingResult.current = announce
          setReconnect((n) => n + 1) // reopen the live progress stream
        },
      }),
    [startSync],
  )

  // Check Drive automatically when the folder hasn't been refreshed for a while.
  const autoChecked = useRef(false)
  useEffect(() => {
    const s = source.data
    if (!s || autoChecked.current || s.status !== 'ready') return
    autoChecked.current = true
    const last = s.lastSyncedAt ? new Date(s.lastSyncedAt).getTime() : 0
    if (Date.now() - last > AUTO_REFRESH_AFTER_MS) refresh(false)
  }, [source.data, refresh])

  // When a refresh the user asked for finishes, say what changed.
  useEffect(() => {
    const run = progress?.run
    if (!awaitingResult.current || !run || run.kind !== 'sync' || run.status === 'running') return
    awaitingResult.current = false
    if (run.status === 'failed') {
      setToast({ message: 'Couldn’t read this folder in Drive' })
      return
    }
    const parts = []
    if (run.added) parts.push(`${run.added} new ${run.added === 1 ? 'photo' : 'photos'}`)
    if (run.removed) parts.push(`${run.removed} removed in Drive`)
    setToast({ message: parts.length ? parts.join(' · ') : 'Up to date with Drive' })
  }, [progress])

  const changeFilter = (f: Filter) => {
    sel.clear()
    setFilter(f)
  }
  const allFavorite = sel.selectedItems.length > 0 && sel.selectedItems.every((it) => it.favorite)
  const allHidden = sel.selectedItems.length > 0 && sel.selectedItems.every((it) => it.hidden)
  const busy = setFavorite.isPending || setHidden.isPending

  const { mutate: favorite } = setFavorite
  const toggleFavorite = useCallback((it: Item) => favorite({ ids: [it.id], on: !it.favorite }), [favorite])
  const clearToast = useCallback(() => setToast(null), [])

  if (source.error) {
    const notFound = source.error instanceof ApiError && (source.error.status === 404 || source.error.status === 401)
    return (
      <div className="px-6 py-24 text-center">
        <p className="font-display text-3xl">{notFound ? 'Folder not found' : 'Couldn’t load this folder'}</p>
        <Link to="/folders" className="mt-4 inline-block text-accent hover:underline">
          Back to folders
        </Link>
      </div>
    )
  }

  const status = progress?.status ?? source.data?.status
  const running = progress?.run?.status === 'running' || sync.isPending
  // Photos in the default view (excludes duplicates, screenshots and hidden ones).
  const count = stats.data?.visible ?? progress?.itemCount ?? source.data?.itemCount ?? 0
  const filtered =
    filter.favorites || filter.type !== '' || filter.folder !== '' || filter.duplicates || filter.clutter || filter.hidden
  const ids = [...sel.selected]
  const lastSynced = source.data?.lastSyncedAt

  return (
    <section className="mx-auto max-w-[1600px] px-4 pb-24 sm:px-6">
      <header className="flex flex-wrap items-end gap-x-4 gap-y-2 sm:gap-x-6 pt-5 sm:pt-10 pb-4">
        <div className="min-w-0">
          <Link to="/folders" className="text-sm text-muted hover:text-text">
            ← Folders
          </Link>
          <h1 className="mt-1 truncate font-display text-3xl tracking-tight sm:text-5xl">
            {source.data?.title ?? ' '}
          </h1>
        </div>
        <p className="pb-1.5 text-sm text-muted">
          {count.toLocaleString()} photos & videos
          {days.length > 0 && !filtered && ` · ${days.length} ${days.length === 1 ? 'day' : 'days'}`}
        </p>
        <div className="ml-auto flex items-center gap-3 pb-1 text-sm">
          {lastSynced && !running && (
            <span className="hidden text-xs text-muted sm:inline">Checked {relativeTime(lastSynced)}</span>
          )}
          <button
            onClick={() => refresh(true)}
            disabled={running || status === 'importing' || status === 'pending'}
            className="flex h-8 items-center gap-1.5 rounded-full border border-border bg-surface px-3 hover:border-text/30 disabled:opacity-60"
            title="Check Drive for new or deleted photos"
          >
            <span className={running ? 'animate-spin' : ''} aria-hidden="true">
              ↻
            </span>
            {running ? 'Checking…' : 'Refresh'}
          </button>
        </div>
      </header>

      <ImportBanner id={id} status={status} progress={progress} onRefresh={() => refresh(true)} />

      {(count > 0 || filtered) && (
        <FolderToolbar
          filter={filter}
          onChange={changeFilter}
          stats={stats.data}
          folders={folders.data ?? []}
          onDownloadAll={() => downloadZip(id)}
        />
      )}

      {items.isPending || (all.length === 0 && (status === 'importing' || status === 'pending')) ? (
        <SkeletonGrid />
      ) : all.length === 0 ? (
        filtered ? (
          <div className="py-24 text-center">
            <p className="text-muted">
              {filter.favorites ? 'No favorites here yet. Tap ♥ on a photo to add it.' : 'Nothing matches these filters.'}
            </p>
            <button onClick={() => changeFilter(defaultFilter)} className="mt-3 text-accent hover:underline">
              Clear filters
            </button>
          </div>
        ) : status === 'ready' ? (
          <p className="py-24 text-center text-muted">No photos or videos in this folder.</p>
        ) : null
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

      {sel.selected.size > 0 && (
        <SelectionBar
          count={sel.selected.size}
          onClear={sel.clear}
          actions={[
            {
              label: (
                <>
                  <Heart filled={allFavorite} size={15} /> {allFavorite ? 'Unfavorite' : 'Favorite'}
                </>
              ),
              onClick: () => setFavorite.mutate({ ids, on: !allFavorite }),
              disabled: busy,
            },
            { label: 'Add to album', onClick: () => setAddingToAlbum(true), disabled: busy },
            {
              label: allHidden ? 'Unhide' : 'Hide',
              onClick: () => setHidden.mutate({ ids, hidden: !allHidden }, { onSuccess: sel.clear }),
              disabled: busy,
            },
            { label: 'Download', onClick: () => downloadZip(id, ids), disabled: busy },
          ]}
        />
      )}

      {addingToAlbum && (
        <AddToAlbum
          ids={ids}
          onClose={() => setAddingToAlbum(false)}
          onDone={(message, albumId) => {
            setAddingToAlbum(false)
            sel.clear()
            setToast({ message, link: { to: `/albums/${albumId}`, label: 'View album' } })
          }}
        />
      )}
      {toast && <Toast toast={toast} onDone={clearToast} />}

      {viewer.index >= 0 && (
        <ErrorBoundary
          onError={viewer.close}
          fallback={(reset) => (
            <div className="fixed inset-x-0 bottom-[calc(4.75rem+env(safe-area-inset-bottom))] sm:bottom-5 z-40 flex justify-center px-4" role="alert">
              <div className="flex items-center gap-3 rounded-full border border-border bg-surface px-4 py-2 text-sm shadow-xl">
                The viewer ran into a problem.
                <button onClick={reset} className="text-accent hover:underline">
                  Dismiss
                </button>
              </div>
            </div>
          )}
        >
          <Viewer
            key={id}
            items={all}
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

function ImportBanner({
  id,
  status,
  progress,
  onRefresh,
}: {
  id: string
  status?: string
  progress: Progress | null
  onRefresh: () => void
}) {
  const run = progress?.run
  const failed = run?.failed ?? 0
  const [showErrors, setShowErrors] = useState(false)
  const errors = useImportErrors(id, showErrors)

  const running = run?.status === 'running'
  const listing = status === 'importing' || status === 'pending' || running
  const pendingThumbs = progress?.pendingThumbs ?? 0

  if (listing && run?.kind === 'sync') {
    return (
      <Banner>
        <div className="flex items-center gap-3 px-4 py-3 text-sm">
          <span className="relative flex h-2.5 w-2.5">
            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-accent opacity-60" />
            <span className="relative inline-flex h-2.5 w-2.5 rounded-full bg-accent" />
          </span>
          Checking Drive for new or deleted photos…
        </div>
      </Banner>
    )
  }
  if (listing) {
    return (
      <Banner>
        <div className="flex items-center gap-3 px-4 py-3 text-sm">
          <span className="relative flex h-2.5 w-2.5">
            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-accent opacity-60" />
            <span className="relative inline-flex h-2.5 w-2.5 rounded-full bg-accent" />
          </span>
          <span>
            Reading your folder… found <strong>{(run?.listed ?? 0).toLocaleString()}</strong> photos and videos so
            far
          </span>
        </div>
        <div className="h-0.5 w-full overflow-hidden bg-surface-2">
          <div className="h-full w-1/3 animate-[slide_1.2s_ease-in-out_infinite] bg-accent" />
        </div>
      </Banner>
    )
  }
  if (pendingThumbs > 0 && status === 'ready') {
    const total = progress?.itemCount ?? 0
    const done = Math.max(total - pendingThumbs, 0)
    return (
      <Banner>
        <div className="px-4 py-3 text-sm">
          Preparing previews… <strong>{done.toLocaleString()}</strong> of {total.toLocaleString()}
        </div>
        <div className="h-0.5 w-full bg-surface-2">
          <div
            className="h-full bg-accent transition-[width] duration-700"
            style={{ width: `${total ? (done / total) * 100 : 0}%` }}
          />
        </div>
      </Banner>
    )
  }
  if (status === 'no_access') {
    return (
      <Banner>
        <div className="px-4 py-3 text-sm">
          <p className="font-medium">We can’t read this folder in Drive right now.</p>
          <p className="mt-1 text-muted">
            Its link sharing may have been turned off, or it was deleted. The photos below are what we saw last time.
            If it was shared with your Google account, or you turn link sharing back on, click{' '}
            <button onClick={onRefresh} className="text-accent hover:underline">
              Refresh
            </button>
            .
          </p>
        </div>
      </Banner>
    )
  }
  if (status === 'error') {
    return (
      <Banner>
        <p className="px-4 py-3 text-sm">
          The last import stopped because of an error.{' '}
          <button onClick={onRefresh} className="text-accent hover:underline">
            Try again
          </button>
        </p>
      </Banner>
    )
  }
  if (failed > 0) {
    return (
      <Banner>
        <div className="px-4 py-3 text-sm">
          <button onClick={() => setShowErrors((v) => !v)} className="text-muted hover:text-text">
            {failed} {failed === 1 ? 'subfolder' : 'subfolders'} couldn’t be read · {showErrors ? 'Hide' : 'Details'}
          </button>
          {showErrors && (
            <ul className="mt-2 space-y-1 text-xs text-muted">
              {errors.data?.map((e, i) => (
                <li key={i}>
                  <span className="text-text">{e.name || 'Folder'}</span>: {e.reason}
                </li>
              ))}
            </ul>
          )}
        </div>
      </Banner>
    )
  }
  return null
}

function Banner({ children }: { children: React.ReactNode }) {
  return <div className="mb-6 overflow-hidden rounded-xl border border-border bg-surface">{children}</div>
}

export function SkeletonGrid() {
  const widths = [260, 180, 300, 220, 190, 280, 240, 170, 310, 200, 230, 260]
  return (
    <div className="mt-8 flex flex-wrap gap-0.5 sm:mt-14 sm:gap-1">
      {widths.map((w, i) => (
        <div
          key={i}
          className="h-28 animate-pulse rounded-[3px] bg-surface-2 sm:h-44"
          style={{ flexGrow: w, flexBasis: w, animationDelay: `${i * 60}ms` }}
        />
      ))}
    </div>
  )
}
