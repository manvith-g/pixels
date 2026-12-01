// Vercel Routing Middleware: forwards /api/* to the Go backend whose address is in the
// BACKEND_URL environment variable (Vercel → Project → Settings → Environment Variables),
// e.g. https://pixels-api.onrender.com
//
// Forwarding (instead of calling the backend directly from the browser) keeps everything on
// one address, so the sign-in cookie works and no CORS setup is needed.
// Local development doesn't use this file: Vite forwards /api to localhost:8080.
import { rewrite } from '@vercel/functions'

export const config = { matcher: '/api/:path*' }

export default function middleware(request: Request) {
  const backend = process.env.BACKEND_URL?.trim().replace(/\/+$/, '')
  if (!backend) {
    return Response.json(
      { error: { code: 'not_configured', message: 'BACKEND_URL is not set in the Vercel project settings.' } },
      { status: 500 },
    )
  }
  const url = new URL(request.url)
  return rewrite(new URL(url.pathname + url.search, backend))
}
