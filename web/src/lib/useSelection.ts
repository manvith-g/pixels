import { useCallback, useEffect, useMemo, useRef, useState } from 'react'

/** Multi-select over an ordered list: click toggles, shift-click selects a range, Esc clears. */
export function useSelection<T extends { id: string }>(items: T[], escEnabled = true) {
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const last = useRef<number | null>(null)

  const onSelect = useCallback(
    (index: number, range: boolean) => {
      const it = items[index]
      if (!it) return
      setSelected((prev) => {
        const next = new Set(prev)
        if (range && last.current !== null) {
          const [a, b] = [Math.min(last.current, index), Math.max(last.current, index)]
          for (let i = a; i <= b; i++) if (items[i]) next.add(items[i].id)
        } else if (next.has(it.id)) next.delete(it.id)
        else next.add(it.id)
        return next
      })
      last.current = index
    },
    [items],
  )

  const clear = useCallback(() => {
    setSelected(new Set())
    last.current = null
  }, [])

  useEffect(() => {
    if (selected.size === 0 || !escEnabled) return
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && clear()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [selected.size, escEnabled, clear])

  // Replace the whole selection (drag-to-select).
  const replace = useCallback((ids: Set<string>) => setSelected(ids), [])

  const selectedItems = useMemo(() => items.filter((it) => selected.has(it.id)), [items, selected])

  return { selected, selectedItems, onSelect, replace, clear }
}
