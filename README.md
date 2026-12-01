# Pixels

Turn a shared Google Drive folder into a beautiful, organized gallery. Read-only toward Drive.

- `web/`: React + Vite + TypeScript + Tailwind
- `server/`: Go API + background worker (chi, pgx, goose, River)
- Database: Postgres on [Neon](https://neon.tech)

**Deploying?** See **[DEPLOY.md](DEPLOY.md)**: backend on Railway, frontend on Vercel, and the
Google Cloud Console changes.

## Features

- Paste a Google Drive folder link (public, or private via Google sign-in); subfolders included
- Gallery by day and moment, justified grid, fullscreen viewer with zoom and video
- Duplicates and screenshots hidden by default; favorites, hide, multi-select (click, shift-click, drag)
- Albums (mix folders, custom order) and public share links (expiry, downloads on/off, revoke)
- Refresh from Drive (new and deleted photos), zip downloads, settings and account deletion

## One-time setup

1. **Requirements:** Go 1.27+, Node 20+.
2. **Database:** create a free project on neon.tech. Copy the **direct** connection string (not the "pooled" one).
3. **Env file:** `cp .env.example .env`, then paste the connection string into `DATABASE_URL`.
4. **Google Cloud:**
   - Create a project at console.cloud.google.com and enable the **Google Drive API**.
   - Create an **API key** restricted to the Drive API, and set `GOOGLE_API_KEY`.
   - Configure the OAuth consent screen (External, **Testing** mode) and add yourself as a test user.
   - Create an **OAuth client ID** (Web application) with the redirect URI
     `http://localhost:8080/api/auth/google/callback`. Set `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`.
   - Generate the token key: `openssl rand -base64 32` → `TOKEN_ENC_KEY`.

## Run locally (two terminals)

```sh
# terminal 1: API + worker on :8080 (runs DB migrations on start)
cd server
go run ./cmd/server

# terminal 2: website on :5173
cd web
npm install
npm run dev
```

Open http://localhost:5173.

`go run ./cmd/server -worker=false` runs the API only. `-api=false` runs the worker only.
Tests: `cd server && go test ./...`.
