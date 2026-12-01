import { useEffect } from 'react'
import { Link } from 'react-router-dom'

export type ToastData = { message: string; link?: { to: string; label: string } }

/** Small confirmation that disappears on its own. */
export function Toast({ toast, onDone }: { toast: ToastData; onDone: () => void }) {
  useEffect(() => {
    const t = setTimeout(onDone, 5000)
    return () => clearTimeout(t)
  }, [toast, onDone])
  return (
    <div className="fixed inset-x-0 bottom-[calc(8.5rem+env(safe-area-inset-bottom))] z-40 flex justify-center px-4 sm:bottom-20" role="status">
      <div className="flex max-w-full items-center gap-3 rounded-full bg-text px-4 py-2 text-sm text-bg shadow-xl">
        {toast.message}
        {toast.link && (
          <Link to={toast.link.to} className="font-medium underline underline-offset-2">
            {toast.link.label}
          </Link>
        )}
      </div>
    </div>
  )
}
