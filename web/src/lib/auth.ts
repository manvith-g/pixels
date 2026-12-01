import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './api'

export type User = {
  id: string
  email: string | null
  name: string
  avatarUrl: string
  isGuest: boolean
  hasDriveAccess: boolean
}

export function useMe() {
  return useQuery({
    queryKey: ['me'],
    queryFn: () => api<{ user: User | null }>('/me').then((r) => r.user),
    retry: false,
  })
}

/** Full-page navigation to Google. `drive` also asks for read-only Drive access. */
export function signInUrl(returnTo = window.location.pathname + window.location.search, drive = false) {
  const p = new URLSearchParams({ return_to: returnTo })
  if (drive) p.set('scope', 'drive')
  return `/api/auth/google/start?${p}`
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api('/auth/logout', { method: 'POST', body: '{}' }),
    onSuccess: () => qc.clear(),
  })
}

export const authErrorMessages: Record<string, string> = {
  denied: 'Sign-in was cancelled.',
  state: 'Sign-in expired or was interrupted. Please try again.',
  exchange: 'Google sign-in failed. Please try again.',
  userinfo: 'Could not read your Google profile. Please try again.',
  server: 'Something went wrong on our side while signing you in.',
}
