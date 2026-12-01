package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"pixels/server/internal/drive"
	"pixels/server/internal/thumbs"
)

func (s *Server) mediaRoutes(r chi.Router) {
	r.Get("/media/{id}", s.mediaDetail)
	r.Get("/media/{id}/thumb/{size}", s.thumb)
	r.Get("/media/{id}/original", s.original)
	r.Get("/media/{id}/large", s.large)
}

// userCanSee is true when the file is in one of the user's folders or albums.
// Expects df = drive_files and $2 = user id.
const userCanSee = `(
	EXISTS (SELECT 1 FROM source_items si JOIN sources src ON src.id = si.source_id
	        WHERE si.file_id = df.id AND src.user_id = $2)
	OR EXISTS (SELECT 1 FROM album_items ai JOIN albums a ON a.id = ai.album_id
	           WHERE ai.file_id = df.id AND a.user_id = $2))`

type fileInfo struct {
	driveID, name, mimeType string
	thumbKeys               map[string]*string
}

func (s *Server) loadFile(ctx context.Context, fileID string) (*fileInfo, error) {
	f := &fileInfo{thumbKeys: map[string]*string{}}
	var grid, preview *string
	err := s.pool.QueryRow(ctx,
		`SELECT drive_file_id, name, mime_type, grid_key, preview_key FROM drive_files WHERE id = $1`, fileID,
	).Scan(&f.driveID, &f.name, &f.mimeType, &grid, &preview)
	f.thumbKeys["grid"], f.thumbKeys["preview"] = grid, preview
	return f, err
}

// credentialForUser picks a Drive client for a file the user can see: one of their
// folders containing it, else the folder recorded when it was added to an album, else
// the public API key (works if the file is shared publicly).
func (s *Server) credentialForUser(ctx context.Context, fileID, userID string) (*drive.Client, error) {
	var sourceID *string
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(
			(SELECT si.source_id FROM source_items si JOIN sources src ON src.id = si.source_id
			 WHERE si.file_id = $1 AND src.user_id = $2 ORDER BY (si.status = 'available') DESC LIMIT 1),
			(SELECT ai.source_id FROM album_items ai JOIN albums a ON a.id = ai.album_id
			 WHERE ai.file_id = $1 AND a.user_id = $2 AND ai.source_id IS NOT NULL LIMIT 1))`,
		fileID, userID).Scan(&sourceID)
	if err != nil {
		return nil, err
	}
	if sourceID == nil {
		return s.publicDrive, nil
	}
	return s.driveFor(ctx, *sourceID)
}

type mediaDetail struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	MimeType    string     `json:"mimeType"`
	SizeBytes   *int64     `json:"sizeBytes"`
	Width       *int       `json:"width"`
	Height      *int       `json:"height"`
	TakenAt     *time.Time `json:"takenAt"`
	DateSource  string     `json:"dateSource"`
	CameraMake  *string    `json:"cameraMake"`
	CameraModel *string    `json:"cameraModel"`
	Lat         *float64   `json:"lat"`
	Lng         *float64   `json:"lng"`
	DurationMs  *int64     `json:"durationMs"`
	Owner       *string    `json:"owner"`
}

func (s *Server) mediaDetail(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var d mediaDetail
	err := s.pool.QueryRow(r.Context(), `
		SELECT df.id, df.name, df.mime_type, df.size_bytes, df.width, df.height, df.taken_at,
		       df.taken_at_source, df.camera_make, df.camera_model, df.lat, df.lng, df.duration_ms, df.owner_name
		FROM drive_files df WHERE df.id = $1 AND `+userCanSee, chi.URLParam(r, "id"), u.ID,
	).Scan(&d.ID, &d.Name, &d.MimeType, &d.SizeBytes, &d.Width, &d.Height, &d.TakenAt, &d.DateSource,
		&d.CameraMake, &d.CameraModel, &d.Lat, &d.Lng, &d.DurationMs, &d.Owner)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "photo not found")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) thumb(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var ok bool
	err := s.pool.QueryRow(r.Context(), `SELECT true FROM drive_files df WHERE df.id = $1 AND `+userCanSee,
		chi.URLParam(r, "id"), u.ID).Scan(&ok)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "thumbnail not available")
		return
	}
	s.serveThumb(w, r, chi.URLParam(r, "id"), chi.URLParam(r, "size"))
}

// serveThumb streams a stored thumbnail. Callers must check access first.
func (s *Server) serveThumb(w http.ResponseWriter, r *http.Request, fileID, size string) {
	if size != "grid" && size != "preview" {
		writeError(w, http.StatusNotFound, "not_found", "unknown size")
		return
	}
	f, err := s.loadFile(r.Context(), fileID)
	if err != nil || f.thumbKeys[size] == nil {
		writeError(w, http.StatusNotFound, "not_found", "thumbnail not available")
		return
	}
	key := *f.thumbKeys[size]
	etag := `"` + key + `"`
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	rc, err := s.store.Open(r.Context(), key)
	if errors.Is(err, os.ErrNotExist) {
		// The file is gone (e.g. the host's disk was reset): rebuild it in the background.
		s.regenerateThumb(r.Context(), fileID)
		writeError(w, http.StatusNotFound, "not_found", "thumbnail not available")
		return
	}
	if err != nil {
		s.serverError(w, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	// Private cache only: keeps thumbnails out of shared proxies.
	w.Header().Set("Cache-Control", "private, max-age=604800")
	w.Header().Set("ETag", etag)
	_, _ = io.Copy(w, rc)
}

// LargeSize is the long edge of the zoom image. Drive renders it from the original, so it
// works for HEIC/RAW too, at a fraction of the original's size.
const LargeSize = 4096

func (s *Server) large(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	fileID := chi.URLParam(r, "id")
	var ok bool
	if err := s.pool.QueryRow(r.Context(), `SELECT true FROM drive_files df WHERE df.id = $1 AND `+userCanSee,
		fileID, u.ID).Scan(&ok); err != nil {
		writeError(w, http.StatusNotFound, "not_found", "photo not found")
		return
	}
	client, err := s.credentialForUser(r.Context(), fileID, u.ID)
	if err != nil {
		client = nil // fall back to the stored preview below
	}
	s.streamLarge(w, r, fileID, client)
}

// streamLarge proxies Drive's large rendering of a photo (fetched on demand, not stored).
// If Drive can't provide it (no access, no rendering, network trouble), it serves our
// stored preview instead: the zoomed photo is less sharp but never broken.
func (s *Server) streamLarge(w http.ResponseWriter, r *http.Request, fileID string, client *drive.Client) {
	f, err := s.loadFile(r.Context(), fileID)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "photo not found")
		return
	}
	if client == nil {
		s.serveThumb(w, r, fileID, "preview")
		return
	}
	body, err := client.FetchThumbnail(r.Context(), f.driveID, "", LargeSize)
	if err != nil {
		slog.Debug("large image unavailable, serving preview", "err", err)
		s.serveThumb(w, r, fileID, "preview")
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, body)
}

func (s *Server) original(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	fileID := chi.URLParam(r, "id")
	var ok bool
	if err := s.pool.QueryRow(r.Context(), `SELECT true FROM drive_files df WHERE df.id = $1 AND `+userCanSee,
		fileID, u.ID).Scan(&ok); err != nil {
		writeError(w, http.StatusNotFound, "not_found", "photo not found")
		return
	}
	client, err := s.credentialForUser(r.Context(), fileID, u.ID)
	if err != nil {
		s.serverError(w, err)
		return
	}
	s.streamOriginal(w, r, fileID, client, true)
}

// streamOriginal proxies the file from Drive. Range requests pass through so videos can
// seek. ?download=1 saves it under its original name, if allowDownload.
func (s *Server) streamOriginal(w http.ResponseWriter, r *http.Request, fileID string, client *drive.Client, allowDownload bool) {
	f, err := s.loadFile(r.Context(), fileID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "photo not found")
		return
	}
	if err != nil {
		s.serverError(w, err)
		return
	}
	wantDownload := r.URL.Query().Get("download") == "1"
	if wantDownload && !allowDownload {
		writeError(w, http.StatusForbidden, "downloads_off", "downloads are turned off for this album")
		return
	}

	resp, err := client.Download(r.Context(), f.driveID, "", r.Header.Get("Range"))
	if errors.Is(err, drive.ErrNoAccess) {
		writeError(w, http.StatusGone, "no_access", "this file is no longer available in Drive")
		return
	}
	if err != nil {
		s.serverError(w, err)
		return
	}
	defer resp.Body.Close()

	h := w.Header()
	h.Set("Content-Type", f.mimeType)
	for _, k := range []string{"Content-Length", "Content-Range", "Last-Modified"} {
		if v := resp.Header.Get(k); v != "" {
			h.Set(k, v)
		}
	}
	h.Set("Accept-Ranges", "bytes")
	h.Set("Cache-Control", "private, max-age=3600")
	disposition := "inline"
	if wantDownload {
		disposition = "attachment"
	}
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.name}))
	h.Set("X-Content-Type-Options", "nosniff")

	w.WriteHeader(resp.StatusCode) // 200 or 206
	if _, err := io.Copy(w, resp.Body); err != nil {
		slog.Debug("original stream ended", "err", fmt.Sprint(err)) // usually the viewer seeking/closing
	}
}

// regenerateThumb marks a file whose thumbnail is missing on disk as pending and queues a
// thumbnail job. The conditional update makes it happen once, however many requests ask.
func (s *Server) regenerateThumb(ctx context.Context, fileID string) {
	var sourceID string
	err := s.pool.QueryRow(ctx, `
		WITH f AS (
			UPDATE drive_files SET thumb_status = 'pending', updated_at = now()
			WHERE id = $1 AND thumb_status = 'done' RETURNING id)
		SELECT si.source_id FROM f JOIN source_items si ON si.file_id = f.id LIMIT 1`, fileID).Scan(&sourceID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			slog.Error("regenerate thumbnail", "file", fileID, "err", err)
		}
		return
	}
	if err := thumbs.Enqueue(ctx, s.queue, sourceID, []string{fileID}); err != nil {
		slog.Error("queue thumbnail", "file", fileID, "err", err)
	}
}
