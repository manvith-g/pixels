import { useCallback, useRef } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'

/**
 * Viewer state lives in the URL (?photo=<id>) so photo links, refresh and the browser
 * Back button all work. Opening pushes a history entry; closing goes back to it.
 */
export function useViewer(items: { id: string }[]) {
  const [params, setParams] = useSearchParams()
  const navigate = useNavigate()
  const openedInApp = useRef(false)

  const photoId = params.get('photo')
  const index = photoId ? items.findIndex((it) => it.id === photoId) : -1

  const open = useCallback(
    (i: number) => {
      const it = items[i]
      if (!it) return
      openedInApp.current = true
      setParams((p) => {
        p.set('photo', it.id)
        return p
      })
    },
    [items, setParams],
  )

  const change = useCallback(
    (id: string) =>
      setParams(
        (p) => {
          p.set('photo', id)
          return p
        },
        { replace: true },
      ),
    [setParams],
  )

  const close = useCallback(() => {
    if (openedInApp.current) {
      openedInApp.current = false
      navigate(-1) // back to the URL without ?photo
    } else {
      setParams(
        (p) => {
          p.delete('photo')
          return p
        },
        { replace: true },
      )
    }
  }, [navigate, setParams])

  return { index, open, change, close }
}
