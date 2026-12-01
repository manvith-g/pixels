import { useWindowVirtualizer } from '@tanstack/react-virtual'
import { memo, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type MouseEvent } from 'react'
import { blurhashToDataURL } from '../lib/blurhash'
import { formatDuration, formatTime } from '../lib/format'
import { buildRows, type Day, type Tile } from '../lib/layout'
import type { Item } from '../lib/sources'
import { useBoxSelect, type Rect } from '../lib/useBoxSelect'

// Tighter gaps on phones so photos get more of the small screen.
const gapFor = (width: number) => (width < 640 ? 2 : 4)
const LONG_PRESS_MS = 450

function targetHeightFor(width: number) {
  if (width < 480) return 120
  if (width < 900) return 170
  return 230
}

type Props = {
  days: Day[]
  onOpen: (index: number) => void
  // Optional: omitted on public share pages (view-only).
  selected?: Set<string>
  onSelect?: (index: number, range: boolean) => void
  /** Drag-to-select on desktop: receives the full new selection. */
  onSelectMany?: (ids: Set<string>) => void
  onFavorite?: (item: Item) => void
  thumbUrl?: (id: string) => string
}

const noSelection = new Set<string>()
const defaultThumb = (id: string) => `/api/media/${id}/thumb/grid`

const rowSize = (row: { kind: string; height: number }, gap: number) => row.height + (row.kind === 'row' ? gap : 0)

/** Day-grouped justified grid. Only rows near the viewport are rendered. */
export function JustifiedGallery({
  days,
  onOpen,
  selected = noSelection,
  onSelect,
  onSelectMany,
  onFavorite,
  thumbUrl = defaultThumb,
}: Props) {
  const ref = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(0)
  const [offsetTop, setOffsetTop] = useState(0)

  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const update = () => {
      setWidth(el.clientWidth)
      setOffsetTop(el.getBoundingClientRect().top + window.scrollY)
    }
    update()
    const ro = new ResizeObserver(update)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  const gap = gapFor(width)
  const rows = useMemo(() => buildRows(days, width, targetHeightFor(width), gap), [days, width, gap])
  const selecting = selected.size > 0

  const virtualizer = useWindowVirtualizer({
    count: rows.length,
    estimateSize: (i) => rowSize(rows[i], gap),
    overscan: 8,
    scrollMargin: offsetTop,
    getItemKey: (i) => rows[i].key,
  })

  // Row heights are computed, not measured: re-measure whenever the layout changes.
  useEffect(() => {
    virtualizer.measure()
  }, [rows, virtualizer])

  // Every tile's rectangle in container coordinates, straight from the layout (so
  // drag-select also covers rows that are scrolled out of view and not rendered).
  const tileRects = useMemo(() => {
    const out: Rect[] = []
    let y = 0
    for (const row of rows) {
      if (row.kind === 'row') {
        let x = 0
        for (const t of row.tiles) {
          out.push({ x, y, w: t.width, h: t.height, id: t.item.id })
          x += t.width + gap
        }
      }
      y += rowSize(row, gap)
    }
    return out
  }, [rows, gap])
  const getRects = useCallback(() => tileRects, [tileRects])
  const boxSelect = useBoxSelect(ref, getRects, selected, onSelectMany)
  const box = boxSelect.box

  return (
    <div
      ref={ref}
      className="relative w-full"
      style={{ height: virtualizer.getTotalSize() }}
      onPointerDown={boxSelect.onPointerDown}
      onClickCapture={boxSelect.onClickCapture}
    >
      {virtualizer.getVirtualItems().map((v) => {
        const row = rows[v.index]
        return (
          <div
            key={v.key}
            className="absolute top-0 left-0 w-full"
            style={{ transform: `translateY(${v.start - virtualizer.options.scrollMargin}px)` }}
          >
            {row.kind === 'header' ? (
              <h2 className="flex h-14 items-end pb-3 text-sm font-medium">
                {row.label}
                <span className="ml-2 font-normal text-muted">{row.count}</span>
              </h2>
            ) : row.kind === 'moment' ? (
              <h3 className="flex h-[34px] items-center text-xs text-muted">
                <span className="mr-2 h-px w-3 bg-border" />
                {row.label}
                <span className="ml-1.5 opacity-70">· {row.count}</span>
              </h3>
            ) : (
              <div className="flex" style={{ gap, height: row.height }}>
                {row.tiles.map((t) => (
                  <GalleryTile
                    key={t.item.id}
                    tile={t}
                    selected={selected.has(t.item.id)}
                    selecting={selecting}
                    onOpen={onOpen}
                    onSelect={onSelect}
                    onFavorite={onFavorite}
                    thumbUrl={thumbUrl}
                  />
                ))}
              </div>
            )}
          </div>
        )
      })}
      {box && (
        <div
          aria-hidden="true"
          className="pointer-events-none absolute z-10 rounded-sm border border-accent bg-accent/15"
          style={{
            left: Math.min(box.x0, box.x1),
            top: Math.min(box.y0, box.y1),
            width: Math.abs(box.x1 - box.x0),
            height: Math.abs(box.y1 - box.y0),
          }}
        />
      )}
    </div>
  )
}

type TileProps = {
  tile: Tile
  selected: boolean
  selecting: boolean
  onOpen: (i: number) => void
  onSelect?: (i: number, range: boolean) => void
  onFavorite?: (item: Item) => void
  thumbUrl: (id: string) => string
}

const GalleryTile = memo(function GalleryTile({
  tile,
  selected,
  selecting,
  onOpen,
  onSelect,
  onFavorite,
  thumbUrl,
}: TileProps) {
  const { item } = tile
  const [loaded, setLoaded] = useState(false)
  const placeholder = item.blurhash ? blurhashToDataURL(item.blurhash) : undefined
  const isVideo = item.mimeType.startsWith('video/')

  // Touch: holding a photo selects it; the tap that ends the hold is then ignored.
  const press = useRef<{ timer: number; x: number; y: number; fired: boolean } | null>(null)
  const cancelPress = () => {
    if (press.current) window.clearTimeout(press.current.timer)
  }
  useEffect(() => cancelPress, [])

  const activate = (e: MouseEvent | { shiftKey: boolean }) => {
    if (press.current?.fired) {
      press.current = null
      return
    }
    if (onSelect && (selecting || e.shiftKey)) onSelect(tile.index, e.shiftKey)
    else onOpen(tile.index)
  }

  return (
    <div
      role="button"
      tabIndex={0}
      onClick={activate}
      onPointerDown={(e) => {
        if (e.pointerType !== 'touch' || !onSelect) return
        cancelPress()
        const state = { x: e.clientX, y: e.clientY, fired: false, timer: 0 }
        state.timer = window.setTimeout(() => {
          state.fired = true
          navigator.vibrate?.(10)
          onSelect(tile.index, false)
        }, LONG_PRESS_MS)
        press.current = state
      }}
      onPointerMove={(e) => {
        const p = press.current
        if (p && !p.fired && Math.hypot(e.clientX - p.x, e.clientY - p.y) > 10) cancelPress()
      }}
      onPointerUp={() => {
        const p = press.current
        if (!p) return
        if (!p.fired) cancelPress()
        // Some phones send no click after a long press: forget it shortly after either way.
        else window.setTimeout(() => press.current === p && (press.current = null), 300)
      }}
      onPointerCancel={cancelPress}
      onContextMenu={(e) => {
        // Stop the phone's own long-press menu (save image, etc.) on gallery tiles.
        if (onSelect) e.preventDefault()
      }}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault()
          activate(e)
        }
      }}
      className={`group relative shrink-0 cursor-pointer overflow-hidden rounded-[3px] bg-surface-2 outline-offset-2 select-none [-webkit-touch-callout:none] ${
        selected ? 'ring-[3px] ring-accent' : ''
      }`}
      style={{
        width: tile.width,
        height: tile.height,
        backgroundImage: placeholder ? `url(${placeholder})` : undefined,
        backgroundSize: 'cover',
      }}
      aria-label={item.name}
      aria-pressed={selecting ? selected : undefined}
    >
      {item.thumbStatus === 'done' ? (
        <img
          src={thumbUrl(item.id)}
          alt=""
          loading="lazy"
          decoding="async"
          draggable={false}
          onLoad={() => setLoaded(true)}
          className={`h-full w-full object-cover transition duration-500 ease-out ${
            selected ? 'scale-[0.92] rounded-sm' : 'group-hover:scale-[1.03]'
          } ${loaded ? '' : 'opacity-0'} ${item.hidden || item.unavailable ? 'opacity-35 grayscale' : ''}`}
        />
      ) : (
        <span className="absolute inset-0 flex items-end p-2 text-left text-[11px] leading-tight text-muted">
          {item.thumbStatus === 'pending' && <span className="absolute inset-0 animate-pulse bg-surface-2/60" />}
          <span className="relative truncate">{item.thumbStatus === 'failed' ? 'No preview' : item.name}</span>
        </span>
      )}

      <span className="pointer-events-none absolute inset-0 bg-gradient-to-b from-black/35 via-transparent to-black/35 opacity-0 transition group-hover:opacity-100" />

      {/* select */}
      {onSelect && (
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation()
          onSelect(tile.index, e.shiftKey)
        }}
        aria-label={selected ? 'Deselect' : 'Select'}
        className={`absolute top-1.5 left-1.5 flex h-6 w-6 items-center justify-center rounded-full border-2 transition ${
          selected
            ? 'border-accent bg-accent text-accent-contrast opacity-100'
            : `border-white/90 bg-black/20 text-transparent ${selecting ? 'opacity-100' : 'opacity-0 group-hover:opacity-100'}`
        }`}
      >
        <svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true">
          <path d="M3.5 8.5l3 3 6-7" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </button>
      )}

      {/* favorite */}
      {!selecting && onFavorite && (
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation()
            onFavorite(item)
          }}
          aria-label={item.favorite ? 'Remove from favorites' : 'Add to favorites'}
          className={`absolute right-1.5 bottom-1.5 flex h-7 w-7 items-center justify-center rounded-full text-white drop-shadow transition active:scale-90 ${
            item.favorite ? 'opacity-100' : 'opacity-0 group-hover:opacity-100'
          }`}
        >
          <Heart filled={item.favorite} />
        </button>
      )}

      <div className="pointer-events-none absolute top-1.5 right-1.5 flex gap-1">
        {item.dupCount > 1 && !item.isDuplicate && (
          <Badge title={`${item.dupCount - 1} similar ${item.dupCount === 2 ? 'copy' : 'copies'} hidden`}>
            +{item.dupCount - 1}
          </Badge>
        )}
        {item.isDuplicate && <Badge>Duplicate</Badge>}
        {item.hidden && <Badge>Hidden</Badge>}
        {item.unavailable && <Badge title="This photo was deleted or moved out of the folder in Drive">Removed from Drive</Badge>}
        {isVideo && <Badge>▶ {item.durationMs ? formatDuration(item.durationMs) : 'Video'}</Badge>}
      </div>

      {item.takenAt && !selecting && (
        <span className="pointer-events-none absolute bottom-2 left-2 text-[11px] font-medium text-white opacity-0 drop-shadow transition group-hover:opacity-100">
          {formatTime(item.takenAt)}
        </span>
      )}
    </div>
  )
})

function Badge({ children, title }: { children: React.ReactNode; title?: string }) {
  return (
    <span title={title} className="rounded bg-black/55 px-1.5 py-0.5 text-[10px] font-medium text-white backdrop-blur-sm">
      {children}
    </span>
  )
}

export function Heart({ filled, size = 18 }: { filled: boolean; size?: number }) {
  return (
    <svg viewBox="0 0 24 24" width={size} height={size} aria-hidden="true">
      <path
        d="M12 20.5s-7.5-4.6-9.3-9.2C1.4 8 3.4 4.5 7 4.5c2 0 3.6 1.1 5 3 1.4-1.9 3-3 5-3 3.6 0 5.6 3.5 4.3 6.8-1.8 4.6-9.3 9.2-9.3 9.2z"
        fill={filled ? '#f43f5e' : 'none'}
        stroke={filled ? '#f43f5e' : 'currentColor'}
        strokeWidth="1.8"
        strokeLinejoin="round"
      />
    </svg>
  )
}
