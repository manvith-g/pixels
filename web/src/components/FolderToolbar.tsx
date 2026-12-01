import { useState } from 'react'
import { Heart } from './JustifiedGallery'
import type { Filter, Stats } from '../lib/sources'

type ToolbarProps = {
  filter: Filter
  onChange: (f: Filter) => void
  stats?: Stats
  folders: { path: string; count: number }[]
  onDownloadAll: () => Promise<void>
}

/** Filters for the folder gallery. Hidden-by-default groups appear only when they exist. */
export function FolderToolbar({ filter, onChange, stats, folders, onDownloadAll }: ToolbarProps) {
  const set = (patch: Partial<Filter>) => onChange({ ...filter, ...patch })
  const [downloading, setDownloading] = useState(false)

  return (
    <div className="no-scrollbar -mx-4 mb-2 flex items-center gap-2 overflow-x-auto px-4 text-sm sm:mx-0 sm:flex-wrap sm:overflow-visible sm:px-0 [&>*]:shrink-0">
      <Segmented
        value={filter.favorites ? 'fav' : 'all'}
        onChange={(v) => set({ favorites: v === 'fav' })}
        options={[
          { value: 'all', label: 'All' },
          {
            value: 'fav',
            label: (
              <span className="flex items-center gap-1">
                <Heart filled={filter.favorites} size={14} /> Favorites
                {stats && stats.favorites > 0 && <span className="text-muted">{stats.favorites}</span>}
              </span>
            ),
          },
        ]}
      />

      {stats && stats.videos > 0 && (
        <Segmented
          value={filter.type}
          onChange={(v) => set({ type: v as Filter['type'] })}
          options={[
            { value: '', label: 'Photos & videos' },
            { value: 'photo', label: 'Photos' },
            { value: 'video', label: `Videos ${stats.videos}` },
          ]}
        />
      )}

      {folders.length > 0 && (
        <label className="relative">
          <span className="sr-only">Subfolder</span>
          <select
            value={filter.folder}
            onChange={(e) => set({ folder: e.target.value })}
            className="h-8 appearance-none rounded-full border border-border bg-surface py-0 pr-8 pl-3 text-sm outline-none hover:border-text/30 focus:border-accent"
          >
            <option value="">All subfolders</option>
            {folders.map((f) => (
              <option key={f.path} value={f.path}>
                {f.path} ({f.count})
              </option>
            ))}
          </select>
          <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-xs text-muted">▾</span>
        </label>
      )}

      <div className="flex items-center gap-2 sm:ml-auto sm:flex-wrap [&>*]:shrink-0">
        {stats && stats.duplicates > 0 && (
          <Toggle on={filter.duplicates} onClick={() => set({ duplicates: !filter.duplicates })}>
            Duplicates <span className="text-muted">{stats.duplicates}</span>
          </Toggle>
        )}
        {stats && stats.clutter > 0 && (
          <Toggle on={filter.clutter} onClick={() => set({ clutter: !filter.clutter })}>
            Screenshots <span className="text-muted">{stats.clutter}</span>
          </Toggle>
        )}
        {stats && stats.hidden > 0 && (
          <Toggle on={filter.hidden} onClick={() => set({ hidden: !filter.hidden })}>
            Hidden <span className="text-muted">{stats.hidden}</span>
          </Toggle>
        )}
        <button
          type="button"
          disabled={downloading}
          onClick={async () => {
            setDownloading(true)
            try {
              await onDownloadAll()
            } finally {
              setTimeout(() => setDownloading(false), 1500)
            }
          }}
          className="h-8 rounded-full border border-border bg-surface px-3 whitespace-nowrap hover:border-text/30 disabled:opacity-60"
          title="Download everything shown by default as a zip (no hidden photos, screenshots or extra copies)"
        >
          {downloading ? 'Preparing…' : 'Download all'}
        </button>
      </div>
    </div>
  )
}

function Segmented<T extends string>({
  value,
  onChange,
  options,
}: {
  value: T
  onChange: (v: T) => void
  options: { value: T; label: React.ReactNode }[]
}) {
  return (
    <div className="flex h-8 rounded-full border border-border bg-surface p-0.5">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          onClick={() => onChange(o.value)}
          aria-pressed={value === o.value}
          className={`rounded-full px-3 whitespace-nowrap transition ${
            value === o.value ? 'bg-text text-bg' : 'text-muted hover:text-text'
          }`}
        >
          {o.label}
        </button>
      ))}
    </div>
  )
}

function Toggle({ on, onClick, children }: { on: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={on}
      className={`flex h-8 items-center gap-1.5 rounded-full border px-3 whitespace-nowrap transition ${
        on ? 'border-accent bg-accent/10 text-text' : 'border-border bg-surface text-muted hover:text-text'
      }`}
    >
      <span className={`h-2 w-2 rounded-full ${on ? 'bg-accent' : 'bg-border'}`} />
      Show {children}
    </button>
  )
}

export type SelectionAction = {
  label: React.ReactNode
  onClick: () => void
  disabled?: boolean
}

/** Floating action bar shown while photos are selected. */
export function SelectionBar({
  count,
  actions,
  onClear,
}: {
  count: number
  actions: SelectionAction[]
  onClear: () => void
}) {
  return (
    <div className="fixed inset-x-0 bottom-[calc(4.75rem+env(safe-area-inset-bottom))] sm:bottom-5 z-40 flex justify-center px-3 sm:px-4">
      <div className="flex max-w-full items-center gap-1 overflow-x-auto rounded-full border border-border bg-surface/95 p-1.5 pl-4 text-sm shadow-2xl backdrop-blur">
        <span className="mr-1 font-medium whitespace-nowrap sm:mr-2">{count} selected</span>
        {actions.map((a, i) => (
          <button
            key={i}
            type="button"
            onClick={a.onClick}
            disabled={a.disabled}
            className="flex items-center gap-1.5 rounded-full px-2.5 py-2 whitespace-nowrap hover:bg-surface-2 disabled:opacity-50 sm:px-3 sm:py-1.5"
          >
            {a.label}
          </button>
        ))}
        <button
          type="button"
          onClick={onClear}
          className="ml-1 rounded-full px-3 py-1.5 text-muted hover:bg-surface-2 hover:text-text"
          aria-label="Clear selection (Esc)"
          title="Clear selection (Esc)"
        >
          ✕
        </button>
      </div>
    </div>
  )
}
