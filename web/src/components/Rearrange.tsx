import {
  closestCenter,
  DndContext,
  DragOverlay,
  KeyboardSensor,
  PointerSensor,
  TouchSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
  type DragStartEvent,
} from '@dnd-kit/core'
import { arrayMove, rectSortingStrategy, SortableContext, sortableKeyboardCoordinates, useSortable } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { useState } from 'react'
import type { Item } from '../lib/sources'

/**
 * Drag-and-drop arrangement of an album. Uniform square tiles make dragging predictable
 * (a justified layout reflows while you drag). Works with mouse, touch (press and hold)
 * and keyboard (focus a tile, Space to pick up, arrows to move, Space to drop).
 */
export function Rearrange({
  items,
  saving,
  onSave,
  onCancel,
}: {
  items: Item[]
  saving: boolean
  onSave: (ids: string[]) => void
  onCancel: () => void
}) {
  const [order, setOrder] = useState(() => items.map((it) => it.id))
  const [active, setActive] = useState<string | null>(null)
  const byId = new Map(items.map((it) => [it.id, it]))
  const changed = order.some((id, i) => id !== items[i]?.id)

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 220, tolerance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )

  function onDragStart(e: DragStartEvent) {
    setActive(String(e.active.id))
  }
  function onDragEnd(e: DragEndEvent) {
    setActive(null)
    const { active: a, over } = e
    if (!over || a.id === over.id) return
    setOrder((o) => arrayMove(o, o.indexOf(String(a.id)), o.indexOf(String(over.id))))
  }

  const activeItem = active ? byId.get(active) : undefined

  return (
    <div>
      <div className="sticky top-14 z-20 -mx-4 mb-4 flex flex-wrap items-center gap-3 border-b border-border bg-bg/90 px-4 py-3 backdrop-blur sm:-mx-6 sm:px-6">
        <p className="text-sm">
          <span className="font-medium">Rearrange</span>
          <span className="ml-2 text-muted">Drag photos into the order you want. On a phone, press and hold first.</span>
        </p>
        <div className="ml-auto flex items-center gap-2 text-sm">
          <button
            onClick={() => setOrder(items.map((it) => it.id))}
            disabled={!changed || saving}
            className="h-8 px-2 text-muted hover:text-text disabled:opacity-40"
          >
            Reset
          </button>
          <button onClick={onCancel} disabled={saving} className="h-8 rounded-full border border-border px-3">
            Cancel
          </button>
          <button
            onClick={() => onSave(order)}
            disabled={saving}
            className="h-8 rounded-full bg-accent px-4 font-medium text-accent-contrast disabled:opacity-50"
          >
            {saving ? 'Saving…' : 'Save order'}
          </button>
        </div>
      </div>

      <DndContext
        sensors={sensors}
        collisionDetection={closestCenter}
        onDragStart={onDragStart}
        onDragEnd={onDragEnd}
        onDragCancel={() => setActive(null)}
      >
        <SortableContext items={order} strategy={rectSortingStrategy}>
          <ol className="grid grid-cols-3 gap-2 sm:grid-cols-5 lg:grid-cols-8">
            {order.map((id, i) => {
              const it = byId.get(id)
              return it ? <SortableTile key={id} item={it} position={i + 1} /> : null
            })}
          </ol>
        </SortableContext>
        <DragOverlay>
          {activeItem && (
            <div className="aspect-square scale-105 overflow-hidden rounded-lg shadow-2xl ring-2 ring-accent">
              <Thumb item={activeItem} />
            </div>
          )}
        </DragOverlay>
      </DndContext>
    </div>
  )
}

function SortableTile({ item, position }: { item: Item; position: number }) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: item.id })
  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      {...attributes}
      {...listeners}
      aria-label={`${item.name}, position ${position}`}
      className={`relative aspect-square cursor-grab touch-manipulation overflow-hidden rounded-lg bg-surface-2 outline-offset-2 select-none active:cursor-grabbing ${
        isDragging ? 'opacity-30' : ''
      }`}
    >
      <Thumb item={item} />
      <span className="absolute top-1 left-1 rounded bg-black/55 px-1.5 text-[10px] font-medium text-white">
        {position}
      </span>
    </li>
  )
}

function Thumb({ item }: { item: Item }) {
  return item.thumbStatus === 'done' ? (
    <img
      src={`/api/media/${item.id}/thumb/grid`}
      alt=""
      draggable={false}
      className="h-full w-full object-cover"
    />
  ) : (
    <span className="flex h-full items-center justify-center p-1 text-center text-[10px] text-muted">{item.name}</span>
  )
}
