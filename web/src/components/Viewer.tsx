import PhotoSwipe, { type SlideData } from 'photoswipe'
import 'photoswipe/style.css'
import { useEffect, useRef } from 'react'
import { formatDay, formatTime } from '../lib/format'
import type { Item } from '../lib/sources'

const PREVIEW_MAX = 1600
const LARGE_MAX = 4096

type Slide = SlideData & { id: string; item: Item }

/** Where the viewer loads images from (signed-in API, or a public share link). */
export type MediaUrls = {
  thumb: (id: string, size: 'grid' | 'preview') => string
  original: (id: string) => string
  /** Up to 4096px, rendered by Drive (also for HEIC); loaded when zooming in. */
  large: (id: string) => string
}

const defaultUrls: MediaUrls = {
  thumb: (id, size) => `/api/media/${id}/thumb/${size}`,
  original: (id) => `/api/media/${id}/original`,
  large: (id) => `/api/media/${id}/large`,
}

/** Photo size scaled so the long edge is at most `max` (never upscaled). */
function fitSize(it: Item, max: number) {
  const w = it.width ?? 1600
  const h = it.height ?? 1200
  const s = Math.min(1, max / Math.max(w, h))
  return { width: Math.round(w * s), height: Math.round(h * s) }
}

function toSlide(it: Item, urls: MediaUrls): Slide {
  const size = fitSize(it, PREVIEW_MAX)
  const preview = urls.thumb(it.id, 'preview')
  if (it.mimeType.startsWith('video/')) {
    return { ...size, type: 'video', id: it.id, item: it, msrc: it.thumbStatus === 'done' ? preview : undefined }
  }
  if (it.thumbStatus !== 'done') {
    return { ...size, type: 'unavailable', id: it.id, item: it }
  }
  // Two renditions: the stored 1600px preview, and Drive's 4096px version. The slide's
  // size is the large one, so zoom goes deeper, and PhotoSwipe updates `sizes` as you zoom
  // so the browser fetches the large image only when it's actually needed.
  const large = fitSize(it, LARGE_MAX)
  const hasLarge = !!it.width && !!it.height && large.width > size.width
  return {
    ...(hasLarge ? large : size),
    src: preview,
    srcset: hasLarge ? `${preview} ${size.width}w, ${urls.large(it.id)} ${large.width}w` : undefined,
    msrc: urls.thumb(it.id, 'grid'),
    alt: it.name,
    id: it.id,
    item: it,
  }
}

const downloadIcon =
  '<svg aria-hidden="true" class="pswp__icn" viewBox="0 0 32 32" width="32" height="32"><path d="M16 6v14m0 0-5-5m5 5 5-5M8 24h16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>'

type Props = {
  items: Item[]
  index: number
  onChange: (id: string) => void
  onClose: () => void
  /** Omit for view-only (public share links): hides the ♥ button and F shortcut. */
  onFavorite?: (item: Item) => void
  urls?: MediaUrls
  allowDownload?: boolean
}

/**
 * Fullscreen viewer (PhotoSwipe). Swipe/drag, arrow keys, pinch & wheel zoom, Esc to
 * close. Videos stream from Drive through our server.
 */
export function Viewer({ items, index, onChange, onClose, onFavorite, urls = defaultUrls, allowDownload = true }: Props) {
  const callbacks = useRef({ onChange, onClose, onFavorite })
  useEffect(() => {
    callbacks.current = { onChange, onClose, onFavorite }
  })
  const pswpRef = useRef<PhotoSwipe | null>(null)
  const favElRef = useRef<HTMLElement | null>(null)
  const urlsRef = useRef(urls)

  // Open once; later item changes (e.g. more pages loaded) update the data source.
  useEffect(() => {
    let unmounting = false
    const u = urlsRef.current
    const canFavorite = !!callbacks.current.onFavorite
    const pswp = new PhotoSwipe({
      dataSource: items.map((it) => toSlide(it, u)),
      index,
      bgOpacity: 0.97,
      showHideAnimationType: 'fade',
      loop: false,
      wheelToZoom: true,
      preload: [1, 2],
      padding: { top: 56, bottom: 56, left: 0, right: 0 },
    })
    pswpRef.current = pswp

    pswp.on('contentLoad', (e) => {
      const { content } = e
      const slide = content.data as Slide
      if (content.type === 'video') {
        e.preventDefault()
        const v = document.createElement('video')
        v.className = 'pswp__video'
        v.src = u.original(slide.id)
        v.controls = true
        v.playsInline = true
        v.preload = 'metadata'
        if (slide.msrc) v.poster = slide.msrc
        content.element = v as unknown as HTMLImageElement
        content.state = 'loaded'
      } else if (content.type === 'unavailable') {
        e.preventDefault()
        const d = document.createElement('div')
        d.className = 'pswp__unavailable'
        d.textContent = slide.item.thumbStatus === 'pending' ? 'Preview is still being prepared…' : 'No preview available'
        content.element = d as unknown as HTMLImageElement
        content.state = 'loaded'
      }
    })
    pswp.on('contentDeactivate', ({ content }) => {
      if (content.element instanceof HTMLVideoElement) content.element.pause()
    })

    const currentItem = () => (pswp.currSlide?.data as Slide | undefined)?.item
    const toggleFavorite = () => {
      const it = currentItem()
      if (it) callbacks.current.onFavorite?.(it)
    }
    if (canFavorite) {
      pswp.on('keydown', (e) => {
        const k = e.originalEvent.key
        if ((k === 'f' || k === 'F') && !e.originalEvent.ctrlKey && !e.originalEvent.metaKey) {
          e.preventDefault()
          toggleFavorite()
        }
      })
    }

    pswp.on('uiRegister', () => {
      if (canFavorite) {
        pswp.ui?.registerElement({
          name: 'favorite',
          title: 'Favorite (F)',
          order: 7,
          isButton: true,
          html: '',
          onClick: toggleFavorite,
          onInit: (el, p) => {
            favElRef.current = el
            const set = () => renderFavorite(el, (p.currSlide?.data as Slide | undefined)?.item)
            p.on('change', set)
            set()
          },
        })
      }
      if (allowDownload) {
        pswp.ui?.registerElement({
          name: 'download',
          title: 'Download original',
          order: 8,
          isButton: true,
          tagName: 'a',
          html: downloadIcon,
          onInit: (el, p) => {
            el.setAttribute('download', '')
            const set = () => {
              const id = (p.currSlide?.data as Slide | undefined)?.id
              if (id) el.setAttribute('href', `${u.original(id)}?download=1`)
            }
            p.on('change', set)
            set()
          },
        })
      }
      pswp.ui?.registerElement({
        name: 'custom-caption',
        order: 9,
        isButton: false,
        appendTo: 'root',
        onInit: (el, p) => {
          const set = () => {
            const it = (p.currSlide?.data as Slide | undefined)?.item
            el.replaceChildren()
            if (!it) return
            const name = document.createElement('span')
            name.textContent = it.name
            el.append(name)
            const meta = [it.takenAt ? `${formatDay(it.takenAt)} · ${formatTime(it.takenAt)}` : '', it.folder]
              .filter(Boolean)
              .join(' · ')
            if (meta) {
              const m = document.createElement('span')
              m.className = 'pswp__caption-meta'
              m.textContent = meta
              el.append(m)
            }
          }
          p.on('change', set)
          set()
        },
      })
    })
    pswp.on('change', () => {
      const id = (pswp.currSlide?.data as Slide | undefined)?.id
      if (id) callbacks.current.onChange(id)
    })
    pswp.on('close', () => {
      if (!unmounting) callbacks.current.onClose()
    })
    pswp.on('destroy', () => {
      pswpRef.current = null
    })
    pswp.init()

    // The viewer captures pointer input for swiping/zooming, which stops the browser from
    // seeing the mouse "back" side button. Treat it as "close" ourselves.
    const onMouseBack = (e: MouseEvent) => {
      if (e.button !== 3) return
      e.preventDefault()
      e.stopPropagation()
      if (e.type === 'mouseup') pswp.close()
    }
    window.addEventListener('mousedown', onMouseBack, true)
    window.addEventListener('mouseup', onMouseBack, true)

    return () => {
      unmounting = true
      window.removeEventListener('mousedown', onMouseBack, true)
      window.removeEventListener('mouseup', onMouseBack, true)
      // PhotoSwipe ignores destroy() while its opening animation is still running (it
      // routes through close(), which bails out mid-open). That left an orphaned viewer
      // on screen, e.g. after React's dev double-mount or a quick Back press. Marking it as
      // destroying makes destroy() tear down immediately in every state.
      ;(pswp as unknown as { isDestroying: boolean }).isDestroying = true
      pswp.destroy()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Keep the slide list in sync if items change while open (new pages, new thumbnails).
  // Only reload the visible slide when its preview just became available, so a playing
  // video or a zoomed photo isn't interrupted by background refreshes.
  useEffect(() => {
    const pswp = pswpRef.current
    if (!pswp) return
    const before = (pswp.currSlide?.data as Slide | undefined)?.item
    const slides = items.map((it) => toSlide(it, urlsRef.current))
    pswp.options.dataSource = slides
    if (favElRef.current) renderFavorite(favElRef.current, slides[pswp.currIndex]?.item)
    const after = slides[pswp.currIndex]?.item
    if (before && after && before.id === after.id && before.thumbStatus !== after.thumbStatus) {
      pswp.refreshSlideContent(pswp.currIndex)
    }
  }, [items])

  return null
}

const heartPath =
  'M16 26.5s-9.5-5.8-11.8-11.6C2.6 10.8 5.1 6.5 9.6 6.5c2.5 0 4.5 1.4 6.4 3.8 1.9-2.4 3.9-3.8 6.4-3.8 4.5 0 7 4.3 5.4 8.4-2.3 5.8-11.8 11.6-11.8 11.6z'

function renderFavorite(el: HTMLElement, item: Item | undefined) {
  const on = !!item?.favorite
  el.innerHTML = `<svg aria-hidden="true" class="pswp__icn" viewBox="0 0 32 32" width="32" height="32"><path d="${heartPath}" fill="${
    on ? '#f43f5e' : 'none'
  }" stroke="${on ? '#f43f5e' : 'currentColor'}" stroke-width="2" stroke-linejoin="round"/></svg>`
  el.setAttribute('aria-pressed', String(on))
  el.setAttribute('title', on ? 'Remove from favorites (F)' : 'Add to favorites (F)')
}
