import { useEffect, useState } from 'react'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './api'

export type Source = {
  id: string
  title: string
  link: string
  accessMode: 'public' | 'oauth'
  status: 'pending' | 'importing' | 'ready' | 'error' | 'no_access'
  itemCount: number
  lastSyncedAt: string | null
  createdAt: string
  coverFileId: string | null
}

export type Run = {
  id: string
  kind: 'import' | 'sync'
  status: 'running' | 'done' | 'failed'
  listed: number
  thumbnailed: number
  failed: number
  added: number
  removed: number
  startedAt: string
  finishedAt: string | null
}

export type Progress = { status: Source['status']; itemCount: number; pendingThumbs: number; run: Run | null }

export type Item = {
  id: string
  name: string
  mimeType: string
  width: number | null
  height: number | null
  takenAt: string | null
  dateSource: 'exif' | 'filename' | 'drive_created' | 'unknown'
  durationMs: number | null
  folder: string
  thumbStatus: 'pending' | 'done' | 'failed'
  blurhash: string | null
  momentId: string | null
  favorite: boolean
  hidden: boolean
  isClutter: boolean
  dupCount: number
  isDuplicate: boolean
  unavailable?: boolean
}

export type Filter = {
  folder: string
  type: '' | 'photo' | 'video'
  favorites: boolean
  duplicates: boolean
  clutter: boolean
  hidden: boolean
}

export const defaultFilter: Filter = {
  folder: '',
  type: '',
  favorites: false,
  duplicates: false,
  clutter: false,
  hidden: false,
}

function filterQuery(f: Filter) {
  const p = new URLSearchParams()
  if (f.folder) p.set('folder', f.folder)
  if (f.type) p.set('type', f.type)
  for (const k of ['favorites', 'duplicates', 'clutter', 'hidden'] as const) if (f[k]) p.set(k, '1')
  return p.toString()
}

export type Stats = {
  visible: number
  favorites: number
  videos: number
  duplicates: number
  clutter: number
  hidden: number
}

export function useStats(id: string) {
  return useQuery({ queryKey: ['stats', id], queryFn: () => api<Stats>(`/sources/${id}/stats`) })
}

export function useFolders(id: string) {
  return useQuery({
    queryKey: ['folders', id],
    queryFn: () => api<{ folders: { path: string; count: number }[] }>(`/sources/${id}/folders`).then((r) => r.folders),
  })
}

type ItemPages = { pages: { items: Item[]; nextCursor?: string }[]; pageParams: unknown[] }

/** Favorite/unfavorite with an instant (optimistic) update in every loaded view. */
export function useSetFavorite(sourceId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ ids, on }: { ids: string[]; on: boolean }) =>
      ids.length === 1
        ? api(`/media/${ids[0]}/favorite`, { method: on ? 'PUT' : 'DELETE' })
        : api('/media/bulk', { method: 'POST', body: JSON.stringify({ action: on ? 'favorite' : 'unfavorite', ids }) }),
    onMutate: ({ ids, on }) => {
      const set = new Set(ids)
      qc.setQueriesData<ItemPages>({ queryKey: ['items', sourceId] }, (old) =>
        old && {
          ...old,
          pages: old.pages.map((p) => ({
            ...p,
            items: p.items.map((it) => (set.has(it.id) ? { ...it, favorite: on } : it)),
          })),
        },
      )
    },
    onError: () => qc.invalidateQueries({ queryKey: ['items', sourceId] }),
    onSettled: () => qc.invalidateQueries({ queryKey: ['stats', sourceId] }),
  })
}

/** Hide/unhide photos in this folder (Drive is never touched). */
export function useSetHidden(sourceId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ ids, hidden }: { ids: string[]; hidden: boolean }) =>
      api('/media/bulk', {
        method: 'POST',
        body: JSON.stringify({ action: hidden ? 'hide' : 'unhide', ids, sourceId }),
      }),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ['items', sourceId] })
      qc.invalidateQueries({ queryKey: ['stats', sourceId] })
    },
  })
}

/** Starts a zip download (selected photos, or the whole folder when ids is empty). */
export async function downloadZip(sourceId: string, ids: string[] = []) {
  const { url } = await api<{ url: string }>('/downloads', {
    method: 'POST',
    body: JSON.stringify({ sourceId, ids }),
  })
  window.location.assign(url)
}

export function useSources() {
  return useQuery({
    queryKey: ['sources'],
    queryFn: () => api<{ sources: Source[] }>('/sources').then((r) => r.sources),
  })
}

export function useSource(id: string) {
  return useQuery({
    queryKey: ['source', id],
    queryFn: () => api<{ source: Source }>(`/sources/${id}`).then((r) => r.source),
  })
}

export function useAddSource() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (link: string) =>
      api<{ source: Source; existing: boolean }>('/sources', { method: 'POST', body: JSON.stringify({ link }) }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sources'] })
      qc.invalidateQueries({ queryKey: ['me'] }) // a guest user may have been created
    },
  })
}

export function useRenameSource() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, title }: { id: string; title: string }) =>
      api<{ source: Source }>(`/sources/${id}`, { method: 'PATCH', body: JSON.stringify({ title }) }),
    onSuccess: (_, v) => {
      qc.invalidateQueries({ queryKey: ['sources'] })
      qc.invalidateQueries({ queryKey: ['source', v.id] })
    },
  })
}

export function useRemoveSource() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api(`/sources/${id}`, { method: 'DELETE' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['sources'] }),
  })
}

export function useImportErrors(id: string, enabled: boolean) {
  return useQuery({
    queryKey: ['source-errors', id],
    queryFn: () => api<{ errors: { name: string; reason: string }[] }>(`/sources/${id}/errors`).then((r) => r.errors),
    enabled,
  })
}

/** Live import progress over Server-Sent Events. Refreshes items as new ones are found. */
export function useImportProgress(id: string, reconnect = 0) {
  const qc = useQueryClient()
  const [progress, setProgress] = useState<Progress | null>(null)

  useEffect(() => {
    const es = new EventSource(`/api/sources/${id}/events`)
    let lastKey = ''
    let lastRefresh = 0
    let timer: ReturnType<typeof setTimeout> | undefined
    let followUp: ReturnType<typeof setTimeout> | undefined

    // Refetch the grid when new items or thumbnails appear, at most every 2 seconds.
    const refreshItems = () => {
      clearTimeout(timer)
      const wait = Math.max(0, lastRefresh + 2000 - Date.now())
      timer = setTimeout(() => {
        lastRefresh = Date.now()
        qc.invalidateQueries({ queryKey: ['items', id] })
        qc.invalidateQueries({ queryKey: ['stats', id] })
      }, wait)
    }

    es.addEventListener('progress', (e) => {
      const p = JSON.parse((e as MessageEvent).data) as Progress
      setProgress(p)
      const key = `${p.itemCount}:${p.pendingThumbs}`
      if (key !== lastKey) {
        lastKey = key
        refreshItems()
      }
    })
    es.addEventListener('done', () => {
      es.close()
      clearTimeout(timer)
      qc.invalidateQueries({ queryKey: ['source', id] })
      qc.invalidateQueries({ queryKey: ['sources'] })
      qc.invalidateQueries({ queryKey: ['items', id] })
      qc.invalidateQueries({ queryKey: ['stats', id] })
      qc.invalidateQueries({ queryKey: ['folders', id] })
      // Moments and duplicate grouping finish shortly after the last thumbnail.
      followUp = setTimeout(() => {
        qc.invalidateQueries({ queryKey: ['items', id] })
        qc.invalidateQueries({ queryKey: ['stats', id] })
      }, 20_000)
    })
    es.onerror = () => es.close()
    return () => {
      clearTimeout(timer)
      clearTimeout(followUp)
      es.close()
    }
  }, [id, qc, reconnect])

  return progress
}

export function useItems(id: string, filter: Filter = defaultFilter) {
  const fq = filterQuery(filter)
  return useInfiniteQuery({
    queryKey: ['items', id, fq],
    queryFn: ({ pageParam }) =>
      api<{ items: Item[]; nextCursor?: string }>(
        `/sources/${id}/items?limit=500${fq ? `&${fq}` : ''}${pageParam ? `&cursor=${encodeURIComponent(pageParam)}` : ''}`,
      ),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor,
    placeholderData: (prev) => prev, // keep showing the old grid while a filter loads
  })
}

/** Re-read the folder in Drive ("Refresh"). Resolves once the refresh has started. */
export function useSync(id: string) {
  return useMutation({
    mutationFn: () => api<{ run: Run }>(`/sources/${id}/sync`, { method: 'POST', body: '{}' }),
  })
}
