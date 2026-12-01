package httpapi

import (
	"archive/zip"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"pixels/server/internal/drive"
)

// Zip downloads: the browser POSTs what it wants (JSON, CSRF-safe) and gets a short-lived
// one-time URL, then navigates to it so the browser's own download manager streams it.

const (
	maxZipFiles   = 3000
	downloadTTL   = 5 * time.Minute
	zipNameLength = 80
)

type downloadReq struct {
	userID   string   // owner of the request ("" for public share links)
	public   bool     // created from a share link: no session needed to fetch it
	fileIDs  []string // selected photos
	sourceID string   // whole folder (default view)
	albumID  string   // whole album
	ownerID  string   // album owner (public share links)
	name     string
	expires  time.Time
}

var (
	dlMu      sync.Mutex
	downloads = map[string]downloadReq{}
)

// newDownload stores a request and returns its one-time URL.
func newDownload(req downloadReq) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	req.expires = time.Now().Add(downloadTTL)
	dlMu.Lock()
	defer dlMu.Unlock()
	for k, v := range downloads { // drop expired requests
		if time.Now().After(v.expires) {
			delete(downloads, k)
		}
	}
	downloads[token] = req
	return "/api/downloads/" + token
}

func (s *Server) downloadRoutes(r chi.Router) {
	r.Post("/downloads", s.createDownload)
	r.Get("/downloads/{token}", s.streamDownload)
}

// createDownload: selected photos (ids) or a whole folder (sourceId).
func (s *Server) createDownload(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		IDs      []string `json:"ids"`
		SourceID string   `json:"sourceId"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.IDs) == 0 && body.SourceID == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "nothing to download")
		return
	}
	if len(body.IDs) > maxZipFiles {
		writeError(w, http.StatusBadRequest, "too_many", fmt.Sprintf("at most %d photos per download", maxZipFiles))
		return
	}
	name := "Photos"
	if body.SourceID != "" {
		src, err := s.sources.Get(r.Context(), u.ID, body.SourceID)
		if s.handleSourceErr(w, err) {
			return
		}
		name = src.Title
	}
	if len(body.IDs) > 0 {
		name += fmt.Sprintf(" (%d photos)", len(body.IDs))
	}
	req := downloadReq{userID: u.ID, fileIDs: body.IDs, name: name}
	if len(body.IDs) == 0 {
		req.sourceID = body.SourceID
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": newDownload(req)})
}

type zipEntry struct {
	sourceID, driveID, name, folder string // sourceID "" = public API key
	takenAt                         *time.Time
}

func (s *Server) streamDownload(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	dlMu.Lock()
	req, ok := downloads[token]
	delete(downloads, token) // one-time
	dlMu.Unlock()
	if !ok || time.Now().After(req.expires) {
		writeError(w, http.StatusNotFound, "expired", "this download link has expired")
		return
	}
	if !req.public {
		u := currentUser(r)
		if u == nil || u.ID != req.userID {
			writeError(w, http.StatusNotFound, "expired", "this download link has expired")
			return
		}
	}

	entries, err := s.zipEntries(r, req)
	if err != nil {
		s.serverError(w, err)
		return
	}
	if len(entries) == 0 {
		writeError(w, http.StatusNotFound, "empty", "no photos to download")
		return
	}
	if len(entries) > maxZipFiles {
		entries = entries[:maxZipFiles]
	}

	fname := sanitizeName(req.name)
	if len(fname) > zipNameLength {
		fname = fname[:zipNameLength]
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fname + ".zip"}))
	w.Header().Set("Cache-Control", "no-store")

	zw := zip.NewWriter(w)
	used := map[string]int{}
	var failed []string
	clients := map[string]*drive.Client{"": s.publicDrive}
	keepFolders := req.sourceID != "" // whole folder: keep its subfolder structure

	for _, e := range entries {
		if r.Context().Err() != nil {
			return // user cancelled the download
		}
		client, ok := clients[e.sourceID]
		if !ok {
			if client, err = s.driveFor(r.Context(), e.sourceID); err != nil {
				failed = append(failed, e.name+": "+err.Error())
				continue
			}
			clients[e.sourceID] = client
		}
		resp, err := client.Download(r.Context(), e.driveID, "", "")
		if err != nil {
			failed = append(failed, e.name+": "+err.Error())
			continue
		}
		name := sanitizeName(e.name)
		if keepFolders && e.folder != "" {
			name = path.Join(sanitizePath(e.folder), name)
		}
		name = uniqueName(used, name)
		hdr := &zip.FileHeader{Name: name, Method: zip.Store} // photos are already compressed
		if e.takenAt != nil {
			hdr.Modified = *e.takenAt
		}
		fw, err := zw.CreateHeader(hdr)
		if err != nil {
			resp.Body.Close()
			return
		}
		if _, err := io.Copy(fw, resp.Body); err != nil {
			failed = append(failed, e.name+": download interrupted")
		}
		resp.Body.Close()
	}
	if len(failed) > 0 {
		if fw, err := zw.Create("_could_not_download.txt"); err == nil {
			fmt.Fprintf(fw, "%d files could not be downloaded:\n\n%s\n", len(failed), strings.Join(failed, "\n"))
		}
	}
	if err := zw.Close(); err != nil {
		slog.Debug("zip close", "err", err)
	}
}

func (s *Server) zipEntries(r *http.Request, req downloadReq) ([]zipEntry, error) {
	ctx := r.Context()
	var rows pgx.Rows
	var err error
	switch {
	case req.albumID != "":
		owner := req.ownerID
		if owner == "" {
			owner = req.userID
		}
		// Album: each photo via the folder recorded when added, else any of the owner's folders.
		rows, err = s.pool.Query(ctx, `
			SELECT COALESCE(ai.source_id::text,
			         (SELECT si.source_id::text FROM source_items si JOIN sources src ON src.id = si.source_id
			          WHERE si.file_id = ai.file_id AND src.user_id = $2 LIMIT 1), ''),
			       df.drive_file_id, df.name, '', df.taken_at
			FROM album_items ai JOIN albums a ON a.id = ai.album_id AND a.user_id = $2
			JOIN drive_files df ON df.id = ai.file_id
			WHERE ai.album_id = $1
			ORDER BY df.taken_at NULLS LAST, ai.position
			LIMIT $3`, req.albumID, owner, maxZipFiles)
	case len(req.fileIDs) > 0:
		// Selected photos: any the user can see; use one of their folders' credentials.
		rows, err = s.pool.Query(ctx, `
			SELECT DISTINCT ON (df.id) si.source_id::text, df.drive_file_id, df.name, COALESCE(sf.path, ''), df.taken_at
			FROM drive_files df
			JOIN source_items si ON si.file_id = df.id AND si.status = 'available'
			JOIN sources src ON src.id = si.source_id AND src.user_id = $1
			LEFT JOIN source_folders sf ON sf.id = si.folder_id
			WHERE df.id = ANY($2::uuid[])
			ORDER BY df.id`, req.userID, req.fileIDs)
	default:
		// Whole folder, as shown by default (no hidden photos, screenshots or extra copies).
		rows, err = s.pool.Query(ctx, `
			SELECT si.source_id::text, df.drive_file_id, df.name, COALESCE(sf.path, ''), df.taken_at
			FROM source_items si
			JOIN sources src ON src.id = si.source_id AND src.user_id = $1
			JOIN drive_files df ON df.id = si.file_id
			LEFT JOIN source_folders sf ON sf.id = si.folder_id
			WHERE si.source_id = $2 AND si.status = 'available'
			  AND si.is_dup_primary AND NOT si.hidden AND NOT df.is_clutter
			ORDER BY df.taken_at NULLS LAST, df.id
			LIMIT $3`, req.userID, req.sourceID, maxZipFiles)
	}
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (zipEntry, error) {
		var e zipEntry
		err := r.Scan(&e.sourceID, &e.driveID, &e.name, &e.folder, &e.takenAt)
		return e, err
	})
}

var nameReplacer = strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")

func sanitizeName(n string) string {
	n = strings.TrimSpace(nameReplacer.Replace(n))
	n = strings.TrimLeft(n, ".")
	if n == "" {
		return "photo"
	}
	return n
}

func sanitizePath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = sanitizeName(part)
	}
	return strings.Join(parts, "/")
}

// uniqueName makes "IMG_1.jpg" → "IMG_1 (2).jpg" when two files share a name.
func uniqueName(used map[string]int, name string) string {
	key := strings.ToLower(name)
	used[key]++
	if used[key] == 1 {
		return name
	}
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for n := used[key]; ; n++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, n, ext)
		if used[strings.ToLower(candidate)] == 0 {
			used[strings.ToLower(candidate)] = 1
			return candidate
		}
	}
}
