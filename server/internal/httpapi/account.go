package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"pixels/server/internal/thumbs"
)

func (s *Server) accountRoutes(r chi.Router) {
	r.Get("/me/data", s.myData)
	r.Post("/me/drive/disconnect", s.disconnectDrive)
	r.Delete("/me", s.deleteAccount)
}

// myData summarises what we store for the user (shown on the settings page).
func (s *Server) myData(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var d struct {
		Folders       int `json:"folders"`
		PrivateFolder int `json:"privateFolders"`
		Photos        int `json:"photos"`
		Albums        int `json:"albums"`
		ActiveLinks   int `json:"activeLinks"`
		Favorites     int `json:"favorites"`
	}
	err := s.pool.QueryRow(r.Context(), `
		SELECT
			(SELECT count(*) FROM sources WHERE user_id = $1),
			(SELECT count(*) FROM sources WHERE user_id = $1 AND access_mode = 'oauth'),
			(SELECT count(DISTINCT si.file_id) FROM source_items si JOIN sources s ON s.id = si.source_id
			 WHERE s.user_id = $1 AND si.status = 'available'),
			(SELECT count(*) FROM albums WHERE user_id = $1),
			(SELECT count(*) FROM share_links sl JOIN albums a ON a.id = sl.album_id
			 WHERE a.user_id = $1 AND sl.revoked_at IS NULL AND (sl.expires_at IS NULL OR sl.expires_at > now())),
			(SELECT count(*) FROM favorites WHERE user_id = $1)`, u.ID,
	).Scan(&d.Folders, &d.PrivateFolder, &d.Photos, &d.Albums, &d.ActiveLinks, &d.Favorites)
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) disconnectDrive(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	if err := s.auth.DisconnectDrive(r.Context(), u.ID); err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// deleteAccount requires {"confirm": "DELETE"} so it can't happen by accident.
func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		Confirm string `json:"confirm"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Confirm != "DELETE" {
		writeError(w, http.StatusBadRequest, "confirm", `type DELETE to confirm`)
		return
	}
	if err := s.auth.DeleteAccount(r.Context(), w, u.ID); err != nil {
		s.serverError(w, err)
		return
	}
	if _, err := s.queue.Insert(r.Context(), thumbs.GCArgs{}, nil); err != nil {
		s.serverError(w, err) // account is gone; cleanup will happen on the next sweep
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
