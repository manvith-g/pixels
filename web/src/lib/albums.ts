import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './api'
import type { Item } from './sources'

export type Album = {
  id: string
  title: string
  coverFileId: string | null
  itemCount: number
  activeLinks: number
  createdAt: string
  updatedAt: string
  sortMode: 'date' | 'custom'
}

/** Save a custom arrangement (every photo id, in order); switches the album to custom order. */
export function useSetOrder(albumId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) => api(`/albums/${albumId}/order`, { method: 'PUT', body: JSON.stringify({ ids }) }),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ['album', albumId] })
      qc.invalidateQueries({ queryKey: ['albums'] })
    },
  })
}

export function useSetSortMode(albumId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (mode: 'date' | 'custom') =>
      api(`/albums/${albumId}/sort`, { method: 'PUT', body: JSON.stringify({ mode }) }),
    onSettled: () => qc.invalidateQueries({ queryKey: ['album', albumId] }),
  })
}

export type Share = {
  id: string
  token: string
  allowDownload: boolean
  expiresAt: string | null
  revokedAt: string | null
  viewCount: number
  createdAt: string
  active: boolean
}

export type PublicAlbum = { title: string; ownerName: string; allowDownload: boolean; sortMode: 'date' | 'custom' }

export function useAlbums() {
  return useQuery({
    queryKey: ['albums'],
    queryFn: () => api<{ albums: Album[] }>('/albums').then((r) => r.albums),
  })
}

export function useAlbum(id: string) {
  return useQuery({
    queryKey: ['album', id],
    queryFn: () => api<{ album: Album; items: Item[] }>(`/albums/${id}`),
  })
}

function useInvalidateAlbums() {
  const qc = useQueryClient()
  return (id?: string) => {
    qc.invalidateQueries({ queryKey: ['albums'] })
    if (id) qc.invalidateQueries({ queryKey: ['album', id] })
  }
}

export function useCreateAlbum() {
  const invalidate = useInvalidateAlbums()
  return useMutation({
    mutationFn: ({ title, ids }: { title: string; ids: string[] }) =>
      api<{ album: Album }>('/albums', { method: 'POST', body: JSON.stringify({ title, ids }) }).then((r) => r.album),
    onSuccess: () => invalidate(),
  })
}

export function useAddToAlbum() {
  const invalidate = useInvalidateAlbums()
  return useMutation({
    mutationFn: ({ albumId, ids }: { albumId: string; ids: string[] }) =>
      api<{ added: number }>(`/albums/${albumId}/items`, { method: 'POST', body: JSON.stringify({ ids }) }),
    onSuccess: (_, v) => invalidate(v.albumId),
  })
}

export function useRemoveFromAlbum(albumId: string) {
  const invalidate = useInvalidateAlbums()
  return useMutation({
    mutationFn: (ids: string[]) =>
      api(`/albums/${albumId}/items/remove`, { method: 'POST', body: JSON.stringify({ ids }) }),
    onSuccess: () => invalidate(albumId),
  })
}

export function useRenameAlbum(albumId: string) {
  const invalidate = useInvalidateAlbums()
  return useMutation({
    mutationFn: (title: string) => api(`/albums/${albumId}`, { method: 'PATCH', body: JSON.stringify({ title }) }),
    onSuccess: () => invalidate(albumId),
  })
}

export function useDeleteAlbum() {
  const invalidate = useInvalidateAlbums()
  return useMutation({
    mutationFn: (albumId: string) => api(`/albums/${albumId}`, { method: 'DELETE' }),
    onSuccess: () => invalidate(),
  })
}

export function useSetCover(albumId: string) {
  const invalidate = useInvalidateAlbums()
  return useMutation({
    mutationFn: (fileId: string) => api(`/albums/${albumId}/cover`, { method: 'PUT', body: JSON.stringify({ fileId }) }),
    onSuccess: () => invalidate(albumId),
  })
}

// ---------- share links ----------

export function useShares(albumId: string, enabled = true) {
  return useQuery({
    queryKey: ['shares', albumId],
    queryFn: () => api<{ shares: Share[] }>(`/albums/${albumId}/shares`).then((r) => r.shares),
    enabled,
  })
}

function useInvalidateShares(albumId: string) {
  const qc = useQueryClient()
  return () => {
    qc.invalidateQueries({ queryKey: ['shares', albumId] })
    qc.invalidateQueries({ queryKey: ['all-shares'] })
    qc.invalidateQueries({ queryKey: ['albums'] })
  }
}

export type ShareWithAlbum = Share & {
  albumId: string
  albumTitle: string
  albumCoverFileId: string | null
  albumPhotos: number
}

/** Every share link across all albums (the "Shared links" page). */
export function useAllShares(includeInactive: boolean) {
  return useQuery({
    queryKey: ['all-shares', includeInactive],
    queryFn: () =>
      api<{ shares: ShareWithAlbum[] }>(`/shares${includeInactive ? '?status=all' : ''}`).then((r) => r.shares),
  })
}

export function useCreateShare(albumId: string) {
  const invalidate = useInvalidateShares(albumId)
  return useMutation({
    mutationFn: (opts: { allowDownload: boolean; expiresInDays: number }) =>
      api<{ share: Share }>(`/albums/${albumId}/shares`, { method: 'POST', body: JSON.stringify(opts) }).then(
        (r) => r.share,
      ),
    onSuccess: invalidate,
  })
}

export function useUpdateShare(albumId: string) {
  const invalidate = useInvalidateShares(albumId)
  return useMutation({
    mutationFn: ({ id, ...patch }: { id: string; allowDownload?: boolean; expiresInDays?: number }) =>
      api(`/shares/${id}`, { method: 'PATCH', body: JSON.stringify(patch) }),
    onSuccess: invalidate,
  })
}

export function useRevokeShare(albumId: string) {
  const invalidate = useInvalidateShares(albumId)
  return useMutation({
    mutationFn: (id: string) => api(`/shares/${id}`, { method: 'DELETE' }),
    onSuccess: invalidate,
  })
}

export const shareUrl = (token: string) => `${window.location.origin}/s/${token}`

export async function downloadAlbum(albumId: string) {
  const { url } = await api<{ url: string }>(`/albums/${albumId}/download`, { method: 'POST', body: '{}' })
  window.location.assign(url)
}

export async function downloadShared(token: string) {
  const { url } = await api<{ url: string }>(`/s/${token}/download`, { method: 'POST', body: '{}' })
  window.location.assign(url)
}

/** Favorite/unfavorite a photo from an album page, updating that album instantly. */
export function useAlbumFavorite(albumId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, on }: { id: string; on: boolean }) => api(`/media/${id}/favorite`, { method: on ? 'PUT' : 'DELETE' }),
    onMutate: ({ id, on }) => {
      qc.setQueryData<{ album: Album; items: Item[] }>(['album', albumId], (old) =>
        old && { ...old, items: old.items.map((x) => (x.id === id ? { ...x, favorite: on } : x)) },
      )
    },
    onError: () => qc.invalidateQueries({ queryKey: ['album', albumId] }),
    onSettled: () => qc.invalidateQueries({ queryKey: ['stats'] }),
  })
}
