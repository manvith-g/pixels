import { useCallback, useEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type RefObject } from 'react'

export type Rect = { x: number; y: number; w: number; h: number; id: string }
type Box = { x0: number; y0: number; x1: number; y1: number }

const DRAG_THRESHOLD = 6 // px before a press becomes a drag (so clicks still work)
const EDGE = 70 // px from the viewport edge where auto-scroll kicks in
const MAX_SPEED = 22 // px per frame

/**
 * Drag a rectangle with the mouse to select tiles. Tile rects are in container
 * coordinates (computed from the layout, so off-screen tiles count too). New hits are
 * added to whatever was selected when the drag started. Touch input is ignored so
 * phones keep normal scrolling.
 */
export function useBoxSelect(
  container: RefObject<HTMLElement | null>,
  rects: () => Rect[],
  selected: Set<string>,
  onChange: ((ids: Set<string>) => void) | undefined,
) {
  const [box, setBox] = useState<Box | null>(null)
  const drag = useRef<{ x0: number; y0: number; active: boolean; base: Set<string> } | null>(null)
  const pointer = useRef({ x: 0, y: 0 }) // last client coords
  const suppressClick = useRef(false)
  const raf = useRef(0)
  const cleanup = useRef<() => void>(() => {})
  const latest = useRef({ rects, onChange })
  useEffect(() => {
    latest.current = { rects, onChange }
  })

  // One animation-frame step while the mouse is down: auto-scroll near the viewport
  // edges (which moves content under a still pointer), then recompute the box and hits.
  const frame = useRef<() => void>(() => {})
  useEffect(() => {
    frame.current = () => {
      const d = drag.current
      const el = container.current
      if (!d || !el) return
      const r = el.getBoundingClientRect()
      // Keep the box inside the gallery. (Unclamped, the box could extend below the
      // gallery, make the page taller, and auto-scroll would chase it forever.)
      const clamp = (v: number, max: number) => Math.min(Math.max(v, 0), max)
      const p = {
        x: clamp(pointer.current.x - r.left, el.clientWidth),
        y: clamp(pointer.current.y - r.top, el.clientHeight),
      }
      if (!d.active && Math.hypot(p.x - d.x0, p.y - d.y0) >= DRAG_THRESHOLD) {
        d.active = true
        document.body.style.userSelect = 'none'
      }
      if (d.active) {
        // Auto-scroll only while there is more gallery to reveal in that direction.
        const y = pointer.current.y
        let dy = 0
        if (y < EDGE && r.top < 0) dy = -Math.ceil(((EDGE - y) / EDGE) * MAX_SPEED)
        else if (y > window.innerHeight - EDGE && r.bottom > window.innerHeight)
          dy = Math.ceil(((y - (window.innerHeight - EDGE)) / EDGE) * MAX_SPEED)
        if (dy) window.scrollBy(0, dy)

        const b = { x0: d.x0, y0: d.y0, x1: p.x, y1: p.y }
        setBox(b)
        const [left, right] = [Math.min(b.x0, b.x1), Math.max(b.x0, b.x1)]
        const [top, bottom] = [Math.min(b.y0, b.y1), Math.max(b.y0, b.y1)]
        const next = new Set(d.base)
        for (const rc of latest.current.rects()) {
          if (rc.x < right && rc.x + rc.w > left && rc.y < bottom && rc.y + rc.h > top) next.add(rc.id)
        }
        latest.current.onChange?.(next)
      }
      raf.current = requestAnimationFrame(() => frame.current())
    }
  })

  const end = useCallback(() => {
    cancelAnimationFrame(raf.current)
    cleanup.current()
    if (drag.current?.active) {
      suppressClick.current = true // the click that ends a drag shouldn't open a photo
      setTimeout(() => (suppressClick.current = false), 0)
    }
    drag.current = null
    document.body.style.userSelect = ''
    setBox(null)
  }, [])

  const onPointerDown = useCallback(
    (e: ReactPointerEvent) => {
      if (!latest.current.onChange || e.pointerType !== 'mouse' || e.button !== 0) return
      if ((e.target as HTMLElement).closest('button, a, input')) return // heart/select buttons
      const el = container.current
      if (!el) return
      const r = el.getBoundingClientRect()
      pointer.current = { x: e.clientX, y: e.clientY }
      drag.current = { x0: e.clientX - r.left, y0: e.clientY - r.top, active: false, base: new Set(selected) }
      const move = (ev: PointerEvent) => {
        pointer.current = { x: ev.clientX, y: ev.clientY }
      }
      const key = (ev: KeyboardEvent) => ev.key === 'Escape' && end()
      window.addEventListener('pointermove', move)
      window.addEventListener('pointerup', end, { once: true })
      window.addEventListener('keydown', key)
      cleanup.current = () => {
        window.removeEventListener('pointermove', move)
        window.removeEventListener('pointerup', end)
        window.removeEventListener('keydown', key)
      }
      raf.current = requestAnimationFrame(() => frame.current())
    },
    [container, selected, end],
  )

  useEffect(() => end, [end]) // stop cleanly if unmounted mid-drag

  const onClickCapture = useCallback((e: React.MouseEvent) => {
    if (suppressClick.current) {
      e.stopPropagation()
      e.preventDefault()
    }
  }, [])

  return { box, onPointerDown, onClickCapture }
}
