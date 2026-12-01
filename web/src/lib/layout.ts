import type { Item } from './sources'
import { dayKey, formatDay, formatTime } from './format'

export type Day = { key: string; label: string; items: Item[] }

export type Tile = { item: Item; index: number; width: number; height: number }

export type Row =
  | { kind: 'header'; key: string; label: string; count: number; height: number }
  | { kind: 'moment'; key: string; label: string; count: number; height: number }
  | { kind: 'row'; key: string; tiles: Tile[]; height: number }

export const HEADER_HEIGHT = 56
export const MOMENT_HEIGHT = 34

/** Aspect ratio used for layout, clamped so panoramas/strips don't break rows. */
export function aspect(item: Item) {
  if (!item.width || !item.height) return 4 / 3
  return Math.min(Math.max(item.width / item.height, 0.4), 3)
}

export function groupByDay(items: Item[]): Day[] {
  const out: Day[] = []
  for (const it of items) {
    const key = it.takenAt ? dayKey(it.takenAt) : 'unknown'
    let d = out[out.length - 1]
    if (!d || d.key !== key) {
      d = { key, label: it.takenAt ? formatDay(it.takenAt) : 'Date unknown', items: [] }
      out.push(d)
    }
    d.items.push(it)
  }
  return out
}

/** Consecutive runs of the same moment within a day. */
function splitMoments(items: Item[]) {
  const runs: Item[][] = []
  for (const it of items) {
    const last = runs[runs.length - 1]
    if (last && last[0].momentId === it.momentId) last.push(it)
    else runs.push([it])
  }
  return runs
}

function momentLabel(items: Item[]) {
  const first = items[0].takenAt
  const last = items[items.length - 1].takenAt
  if (!first || !last) return ''
  const a = formatTime(first)
  const b = formatTime(last)
  return a === b ? a : `${a} – ${b}`
}

/**
 * Justified layout: each row is scaled so its photos exactly fill the width while
 * keeping their aspect ratios. The last row of a moment keeps the target height instead
 * of stretching. `index` is the photo's position in the flat list (for the viewer).
 * Days with several moments get a small time-range heading per moment.
 */
export function buildRows(days: Day[], width: number, targetHeight: number, gap: number): Row[] {
  const rows: Row[] = []
  if (width <= 0) return rows
  let index = 0

  for (const day of days) {
    // A group with an empty label (custom-ordered albums) has no heading or moments.
    const plain = day.label === ''
    if (!plain) {
      rows.push({ kind: 'header', key: `h-${day.key}`, label: day.label, count: day.items.length, height: HEADER_HEIGHT })
    }
    const runs = plain ? [day.items] : splitMoments(day.items)
    const showMoments = runs.length > 1

    for (const run of runs) {
      if (showMoments) {
        rows.push({
          kind: 'moment',
          key: `m-${run[0].momentId ?? run[0].id}-${run[0].id}`,
          label: momentLabel(run),
          count: run.length,
          height: MOMENT_HEIGHT,
        })
      }

      let pending: { item: Item; ar: number; index: number }[] = []
      let arSum = 0
      const flush = (last: boolean) => {
        if (!pending.length) return
        const gaps = gap * (pending.length - 1)
        let h = (width - gaps) / arSum
        if (last && h > targetHeight) h = targetHeight // don't blow up a short final row
        h = Math.min(h, targetHeight * 1.6)
        let used = 0
        const tiles = pending.map((p, i) => {
          // Round widths and give the remainder to the last tile so rows end flush.
          const isLastTile = i === pending.length - 1
          const w = isLastTile && !last ? width - gaps - used : Math.round(p.ar * h)
          used += w
          return { item: p.item, index: p.index, width: w, height: Math.round(h) }
        })
        rows.push({ kind: 'row', key: `r-${tiles[0].item.id}`, tiles, height: Math.round(h) })
        pending = []
        arSum = 0
      }

      for (const item of run) {
        const ar = aspect(item)
        pending.push({ item, ar, index: index++ })
        arSum += ar
        if (arSum * targetHeight + gap * (pending.length - 1) >= width) flush(false)
      }
      flush(true)
    }
  }
  return rows
}
