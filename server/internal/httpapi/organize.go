package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"pixels/server/internal/sources"
)

func (s *Server) organizeRoutes(r chi.Router) {
	r.Get("/sources/{id}/stats", s.sourceStats)
	r.Get("/sources/{id}/folders", s.sourceFolders)
	r.Put("/media/{id}/favorite", s.favorite(true))
	r.Delete("/media/{id}/favorite", s.favorite(false))
	r.Post("/media/bulk", s.bulk)
}

func parseFilter(r *http.Request) sources.ItemFilter {
	q := r.URL.Query()
	on := func(k string) bool { return q.Get(k) == "1" || q.Get(k) == "true" }
	f := sources.ItemFilter{
		Folder:         q.Get("folder"),
		FavoritesOnly:  on("favorites"),
		ShowDuplicates: on("duplicates"),
		ShowClutter:    on("clutter"),
		ShowHidden:     on("hidden"),
	}
	if t := q.Get("type"); t == "photo" || t == "video" {
		f.Type = t
	}
	return f
}

func (s *Server) sourceStats(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	st, err := s.sources.Stats(r.Context(), u.ID, chi.URLParam(r, "id"))
	if s.handleSourceErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) sourceFolders(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	list, err := s.sources.Folders(r.Context(), u.ID, chi.URLParam(r, "id"))
	if s.handleSourceErr(w, err) {
		return
	}
	if list == nil {
		list = []sources.FolderCount{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"folders": list})
}

func (s *Server) favorite(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := s.requireUser(w, r)
		if u == nil {
			return
		}
		if err := s.sources.SetFavorite(r.Context(), u.ID, []string{chi.URLParam(r, "id")}, on); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "could not update favorite")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "favorite": on})
	}
}

// bulk applies an action to many photos: favorite, unfavorite, hide, unhide.
func (s *Server) bulk(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		Action   string   `json:"action"`
		IDs      []string `json:"ids"`
		SourceID string   `json:"sourceId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil || len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "expected {action, ids}")
		return
	}
	var err error
	switch body.Action {
	case "favorite", "unfavorite":
		err = s.sources.SetFavorite(r.Context(), u.ID, body.IDs, body.Action == "favorite")
	case "hide", "unhide":
		err = s.sources.SetHidden(r.Context(), u.ID, body.SourceID, body.IDs, body.Action == "hide")
	default:
		writeError(w, http.StatusBadRequest, "bad_action", "unknown action")
		return
	}
	switch {
	case errors.Is(err, sources.ErrTooMany):
		writeError(w, http.StatusBadRequest, "too_many", err.Error())
	case errors.Is(err, sources.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "folder not found")
	case err != nil:
		writeError(w, http.StatusBadRequest, "bad_request", "could not update photos")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(body.IDs)})
	}
}
