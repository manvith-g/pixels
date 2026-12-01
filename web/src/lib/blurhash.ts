import { decode } from 'blurhash'

const cache = new Map<string, string>()

/** Decodes a blurhash into a tiny data-URL image (cached). CSS scales it up smoothly. */
export function blurhashToDataURL(hash: string, w = 32, h = 32): string | undefined {
  const hit = cache.get(hash)
  if (hit) return hit
  try {
    const pixels = decode(hash, w, h)
    const canvas = document.createElement('canvas')
    canvas.width = w
    canvas.height = h
    const ctx = canvas.getContext('2d')
    if (!ctx) return undefined
    const img = ctx.createImageData(w, h)
    img.data.set(pixels)
    ctx.putImageData(img, 0, 0)
    const url = canvas.toDataURL()
    if (cache.size > 5000) cache.clear()
    cache.set(hash, url)
    return url
  } catch {
    return undefined
  }
}
