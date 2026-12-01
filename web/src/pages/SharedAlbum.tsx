import { useTitle } from '../lib/useTitle'
import { useQuery } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ErrorBoundary } from '../components/ErrorBoundary'
import { JustifiedGallery } from '../components/JustifiedGallery'
import { Viewer, type MediaUrls } from '../components/Viewer'
import { downloadShared, type PublicAlbum } from '../lib/albums'
import { ApiError, api } from '../lib/api'
import { groupByDay, type Day } from '../lib/layout'
import type { Item } from '../lib/sources'
import { useViewer } from '../lib/useViewer'
import { SkeletonGrid } from './Folder'

/** Public, view-only album opened from a share link. No account needed. */
export function SharedAlbum() {
  const { token = '' } = useParams()
  const q = useQuery({
    queryKey: ['shared', token],
    queryFn: () => api<{ album: PublicAlbum; items: Item[] }>(`/s/${token}`),
    retry: false,
  })
  useTitle(q.data?.album.title)
  const items = useMemo(() => q.data?.items ?? [], [q.data])
  // Respect the owner's arrangement: custom order is one continuous sequence.
  const custom = q.data?.album.sortMode === 'custom'
  const days = useMemo<Day[]>(
    () => (custom ? [{ key: 'custom', label: '', items }] : groupByDay(items)),
    [custom, items],
  )
  const viewer = useViewer(items)
  const [downloading, setDownloading] = useState(false)

  const urls: MediaUrls = useMemo(
    () => ({
      thumb: (id, size) => `/api/s/${token}/media/${id}/thumb/${size}`,
      original: (id) => `/api/s/${token}/media/${id}/original`,
      large: (id) => `/api/s/${token}/media/${id}/large`,
    }),
    [token],
  )
  const gridUrl = useMemo(() => (id: string) => urls.thumb(id, 'grid'), [urls])

  if (q.error) {
    const gone = q.error instanceof ApiError && q.error.status === 404
    return (
      <Shell>
        <div className="px-6 py-32 text-center">
          <p className="font-display text-4xl">{gone ? 'This link isn’t available' : 'Something went wrong'}</p>
          <p className="mt-3 text-muted">
            {gone ? 'It may have expired, or the owner turned it off.' : 'Please try again in a moment.'}
          </p>
        </div>
      </Shell>
    )
  }

  const album = q.data?.album

  return (
    <Shell>
      <section className="mx-auto max-w-[1600px] px-4 pb-24 sm:px-6">
        <header className="flex flex-wrap items-end gap-x-6 gap-y-3 pt-12 pb-6">
          <div className="min-w-0">
            <h1 className="truncate font-display text-4xl tracking-tight sm:text-6xl">{album?.title ?? ' '}</h1>
            <p className="mt-2 text-sm text-muted">
              {album
                ? `${items.length} ${items.length === 1 ? 'photo' : 'photos'}${album.ownerName ? ` · shared by ${album.ownerName}` : ''}`
                : ' '}
            </p>
          </div>
          {album?.allowDownload && items.length > 0 && (
            <button
              disabled={downloading}
              onClick={async () => {
                setDownloading(true)
                try {
                  await downloadShared(token)
                } finally {
                  setTimeout(() => setDownloading(false), 1500)
                }
              }}
              className="ml-auto h-9 rounded-full border border-border bg-surface px-4 text-sm hover:border-text/30 disabled:opacity-60"
            >
              {downloading ? 'Preparing…' : 'Download all'}
            </button>
          )}
        </header>

        {q.isPending ? (
          <SkeletonGrid />
        ) : items.length === 0 ? (
          <p className="py-24 text-center text-muted">This album is empty.</p>
        ) : (
          <JustifiedGallery days={days} onOpen={viewer.open} thumbUrl={gridUrl} />
        )}

        {viewer.index >= 0 && album && (
          <ErrorBoundary onError={viewer.close} fallback={() => null}>
            <Viewer
              key={token}
              items={items}
              index={viewer.index}
              onChange={viewer.change}
              onClose={viewer.close}
              urls={urls}
              allowDownload={album.allowDownload}
            />
          </ErrorBoundary>
        )}
      </section>
    </Shell>
  )
}

function Shell({ children }: { children: React.ReactNode }) {
  return (
    <div className="min-h-dvh">
      <header className="border-b border-border/60">
        <div className="mx-auto flex h-12 max-w-[1600px] items-center px-4 sm:px-6">
          <Link to="/" className="font-display text-xl leading-none tracking-tight">
            Pixels
          </Link>
        </div>
      </header>
      {children}
    </div>
  )
}
