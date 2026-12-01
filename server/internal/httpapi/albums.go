package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"pixels/server/internal/albums"
)

func (s *Server) albumRoutes(r chi.Router) {
	r.Get("/albums", s.listAlbums)
	r.Post("/albums", s.createAlbum)
	r.Get("/albums/{id}", s.getAlbum)
	r.Patch("/albums/{id}", s.renameAlbum)
	r.Delete("/albums/{id}", s.deleteAlbum)
	r.Post("/albums/{id}/items", s.albumItems(true))
	r.Post("/albums/{id}/items/remove", s.albumItems(false))
	r.Put("/albums/{id}/cover", s.setCover)
	r.Put("/albums/{id}/order", s.setOrder)
	r.Put("/albums/{id}/sort", s.setSortMode)
	r.Get("/albums/{id}/shares", s.listShares)
	r.Post("/albums/{id}/shares", s.createShare)
	r.Get("/shares", s.allShares)
	r.Patch("/shares/{id}", s.updateShare)
	r.Delete("/shares/{id}", s.revokeShare)
	r.Post("/albums/{id}/download", s.albumDownload)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return false
	}
	return true
}

func (s *Server) albumErr(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, albums.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "album not found")
	case errors.Is(err, albums.ErrBadTitle), errors.Is(err, albums.ErrTooMany), errors.Is(err, albums.ErrNotInAlbum):
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	default:
		s.serverError(w, err)
	}
	return true
}

func (s *Server) listAlbums(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u == nil {
		writeJSON(w, http.StatusOK, map[string]any{"albums": []any{}})
		return
	}
	list, err := s.albums.List(r.Context(), u.ID)
	if s.albumErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"albums": list})
}

func (s *Server) createAlbum(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		Title string   `json:"title"`
		IDs   []string `json:"ids"`
	}
	if !decode(w, r, &body) {
		return
	}
	a, err := s.albums.Create(r.Context(), u.ID, body.Title, body.IDs)
	if s.albumErr(w, err) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"album": a})
}

func (s *Server) getAlbum(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	id := chi.URLParam(r, "id")
	a, err := s.albums.Get(r.Context(), u.ID, id)
	if s.albumErr(w, err) {
		return
	}
	items, err := s.albums.Items(r.Context(), id, u.ID)
	if s.albumErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"album": a, "items": items})
}

func (s *Server) renameAlbum(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !decode(w, r, &body) {
		return
	}
	a, err := s.albums.Rename(r.Context(), u.ID, chi.URLParam(r, "id"), body.Title)
	if s.albumErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"album": a})
}

func (s *Server) deleteAlbum(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	if s.albumErr(w, s.albums.Delete(r.Context(), u.ID, chi.URLParam(r, "id"))) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) albumItems(add bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := s.requireUser(w, r)
		if u == nil {
			return
		}
		var body struct {
			IDs []string `json:"ids"`
		}
		if !decode(w, r, &body) {
			return
		}
		id := chi.URLParam(r, "id")
		if add {
			n, err := s.albums.AddItems(r.Context(), u.ID, id, body.IDs)
			if s.albumErr(w, err) {
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"added": n})
			return
		}
		if s.albumErr(w, s.albums.RemoveItems(r.Context(), u.ID, id, body.IDs)) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func (s *Server) setCover(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		FileID string `json:"fileId"`
	}
	if !decode(w, r, &body) {
		return
	}
	if s.albumErr(w, s.albums.SetCover(r.Context(), u.ID, chi.URLParam(r, "id"), body.FileID)) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) setOrder(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if !decode(w, r, &body) {
		return
	}
	err := s.albums.SetOrder(r.Context(), u.ID, chi.URLParam(r, "id"), body.IDs)
	if errors.Is(err, albums.ErrBadOrder) {
		writeError(w, http.StatusConflict, "stale_order", "The album changed meanwhile. Reload and try again.")
		return
	}
	if s.albumErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) setSortMode(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		Mode string `json:"mode"`
	}
	if !decode(w, r, &body) {
		return
	}
	err := s.albums.SetSortMode(r.Context(), u.ID, chi.URLParam(r, "id"), body.Mode)
	if err != nil && !errors.Is(err, albums.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if s.albumErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- share links ----------

func (s *Server) listShares(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	list, err := s.albums.Shares(r.Context(), u.ID, chi.URLParam(r, "id"))
	if s.albumErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": list})
}

// allShares: every link across albums. ?status=all includes expired/turned-off ones.
func (s *Server) allShares(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	list, err := s.albums.AllShares(r.Context(), u.ID, r.URL.Query().Get("status") != "all")
	if s.albumErr(w, err) {
		return
	}
	if list == nil {
		list = []albums.ShareWithAlbum{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": list})
}

// expiryFromDays: 0 = never; otherwise now + days (max one year).
func expiryFromDays(days int) *time.Time {
	if days <= 0 {
		return nil
	}
	t := time.Now().Add(time.Duration(min(days, 365)) * 24 * time.Hour)
	return &t
}

func (s *Server) createShare(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		AllowDownload bool `json:"allowDownload"`
		ExpiresInDays int  `json:"expiresInDays"`
	}
	if !decode(w, r, &body) {
		return
	}
	sh, err := s.albums.CreateShare(r.Context(), u.ID, chi.URLParam(r, "id"), body.AllowDownload, expiryFromDays(body.ExpiresInDays))
	if s.albumErr(w, err) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"share": sh})
}

func (s *Server) updateShare(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		AllowDownload *bool `json:"allowDownload"`
		ExpiresInDays *int  `json:"expiresInDays"`
	}
	if !decode(w, r, &body) {
		return
	}
	var exp *time.Time
	if body.ExpiresInDays != nil {
		exp = expiryFromDays(*body.ExpiresInDays)
	}
	sh, err := s.albums.UpdateShare(r.Context(), u.ID, chi.URLParam(r, "id"), body.AllowDownload, body.ExpiresInDays != nil, exp)
	if s.albumErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"share": sh})
}

func (s *Server) revokeShare(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	if s.albumErr(w, s.albums.RevokeShare(r.Context(), u.ID, chi.URLParam(r, "id"))) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// albumDownload: zip of a whole album (the owner).
func (s *Server) albumDownload(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	a, err := s.albums.Get(r.Context(), u.ID, chi.URLParam(r, "id"))
	if s.albumErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": newDownload(downloadReq{userID: u.ID, albumID: a.ID, name: a.Title})})
}
