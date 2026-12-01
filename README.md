# Pixels

**Drive is for files. Pixels is for memories.**

Paste a Google Drive folder link and get a beautiful photo gallery. Pixels is made for the
folder everyone uploads to after a trip or an event: photos from every phone are merged
into one timeline, sorted by day and moment, with duplicates and screenshots tucked away.
Make albums and share them with a link. Your Drive is never changed.

## Features

- **Open any Drive folder:** paste a link. Folders shared with "Anyone with the link" open
  without an account; private folders open after signing in with Google (view-only access).
  Subfolders are included.
- **Timeline:** photos grouped by day and by moment, in a justified grid that stays smooth with
  thousands of photos. Blurred placeholders while images load.
- **Viewer:** fullscreen, swipe, keyboard shortcuts, sharp zoom, video playback, downloads.
- **Clean-up without deleting:** exact and near-duplicates collapse to one photo; screenshots
  are hidden. Everything can be shown again with a filter.
- **Organize:** favorites, hide, multi-select (click, shift-click, drag to select).
- **Albums:** mix photos from different folders, sort by date or arrange your own order.
- **Share links:** viewers need no account. Optional expiry, downloads on or off, revoke any time.
- **Stays in sync:** refresh a folder to pick up new photos and notice removed ones.
- **Zip downloads** of a folder, a selection, an album or a shared album.
- **Guests and accounts:** use it without signing in; sign in later and everything moves to your
  account. Settings to disconnect Drive or delete your account and data.
- **Light and dark themes.**

## Tech stack

| Part | Built with |
|---|---|
| `web/` | React 19, Vite, TypeScript, Tailwind CSS, TanStack Query & Virtual, PhotoSwipe, dnd-kit |
| `server/` | Go: chi, pgx, goose migrations, River job queue, Google Drive API v3 |
| Database | PostgreSQL ([Neon](https://neon.tech)) |
| Thumbnails | Generated from Drive previews and stored on disk |

The Go server is both the API and a background worker that lists folders, builds thumbnails,
groups moments and finds duplicates.

## Project structure

```
web/                React app
  src/pages/        Landing, Folders, Folder, Albums, Album, Links, Settings, SharedAlbum
  src/components/   Gallery grid, viewer, toolbars, dialogs
  src/lib/          API hooks, layout, selection, formatting
server/
  cmd/server/       Entry point (API + worker)
  internal/
    auth/           Google sign-in, sessions, guest accounts
    access/         Picks the right Drive credentials per folder
    drive/          Google Drive client
    drivelink/      Parses Drive folder links
    sources/        Folders: import, refresh, items
    processing/     Dates, moments, duplicates, screenshots
    thumbs/         Thumbnail jobs and clean-up
    albums/         Albums and share links
    httpapi/        HTTP routes
    db/             Connection and migrations
```

## Setup

1. **Requirements:** Go 1.27+, Node 20+.
2. **Database:** create a free project on neon.tech and copy the **direct** connection string
   (not the "pooled" one).
3. **Settings:** `cp .env.example .env` and fill it in (each setting is explained in the file).
4. **Google Cloud:**
   - Create a project at console.cloud.google.com and enable the **Google Drive API**.
   - Create an **API key** restricted to the Drive API → `GOOGLE_API_KEY`.
   - Configure the OAuth consent screen and create an **OAuth client ID** (Web application)
     with the redirect URI `http://localhost:8080/api/auth/google/callback` and the origin
     `http://localhost:5173` → `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`.
   - Generate an encryption key: `openssl rand -base64 32` → `TOKEN_ENC_KEY`.

## Run locally

Two terminals:

```sh
# Terminal 1: API + background worker on http://localhost:8080
cd server
go run ./cmd/server

# Terminal 2: website on http://localhost:5173
cd web
npm install
npm run dev
```

Open **http://localhost:5173**. Database tables are created automatically on first start.

```sh
cd server && go test ./...     # backend tests
cd web && npm run lint         # frontend checks
cd web && npm run build        # production build of the website
```

`go run ./cmd/server -worker=false` runs only the API; `-api=false` runs only the worker.
