import { useEffect } from 'react'

const APP = 'Pixels'

/** Sets the browser tab title, e.g. "Goa trip · Pixels". */
export function useTitle(title?: string | null) {
  useEffect(() => {
    document.title = title ? `${title} · ${APP}` : APP
    return () => {
      document.title = APP
    }
  }, [title])
}
