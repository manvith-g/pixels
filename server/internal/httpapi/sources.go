package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"pixels/server/internal/drivelink"
	"pixels/server/internal/sources"
)

func (s *Server) sourceRoutes(r chi.Router) {
	r.Post("/sources", s.addSource)
	r.Get("/sources", s.listSources)
	r.Get("/sources/{id}", s.getSource)
	r.Patch("/sources/{id}", s.renameSource)
	r.Delete("/sources/{id}", s.removeSource)
	r.Get("/sources/{id}/events", s.sourceEvents)
	r.Get("/sources/{id}/errors", s.sourceErrors)
	r.Get("/sources/{id}/items", s.sourceItems)
	r.Post("/sources/{id}/sync", s.syncSource)
}

func (s *Server) addSource(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Link string `json:"link"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	// Opening a public folder doesn't require signing in: a guest is created on success.
	currentID := ""
	if u := currentUser(r); u != nil {
		currentID = u.ID
	}
	ensure := func() (string, error) {
		u, err := s.auth.EnsureUser(w, r)
		if err != nil {
			return "", err
		}
		return u.ID, nil
	}
	src, existing, err := s.sources.Add(r.Context(), currentID, ensure, body.Link)
	switch {
	case errors.Is(err, drivelink.ErrFileLink):
		writeError(w, http.StatusBadRequest, "file_link", "That's a link to a single file. Paste the link of the folder instead.")
	case errors.Is(err, drivelink.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_link", "That doesn't look like a Google Drive folder link.")
	case errors.Is(err, sources.ErrAccountNoAccess):
		writeError(w, http.StatusForbidden, "account_no_access",
			"Your Google account doesn't have access to this folder. Ask the owner to share it with you, or sign in with a different account.")
	case errors.Is(err, sources.ErrNeedsGoogleAccess):
		writeError(w, http.StatusForbidden, "needs_google_access",
			"This folder isn't shared publicly. Sign in with a Google account that has access to it.")
	case err != nil:
		s.serverError(w, err)
	case existing:
		writeJSON(w, http.StatusOK, map[string]any{"source": src, "existing": true})
	default:
		writeJSON(w, http.StatusCreated, map[string]any{"source": src, "existing": false})
	}
}

func (s *Server) listSources(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u == nil {
		writeJSON(w, http.StatusOK, map[string]any{"sources": []any{}})
		return
	}
	list, err := s.sources.List(r.Context(), u.ID)
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": list})
}

func (s *Server) getSource(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	src, err := s.sources.Get(r.Context(), u.ID, chi.URLParam(r, "id"))
	if s.handleSourceErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": src})
}

func (s *Server) renameSource(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	src, err := s.sources.Rename(r.Context(), u.ID, chi.URLParam(r, "id"), body.Title)
	if err != nil && !errors.Is(err, sources.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "bad_title", err.Error())
		return
	}
	if s.handleSourceErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": src})
}

func (s *Server) removeSource(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	if s.handleSourceErr(w, s.sources.Remove(r.Context(), u.ID, chi.URLParam(r, "id"))) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) sourceErrors(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	list, err := s.sources.Errors(r.Context(), u.ID, chi.URLParam(r, "id"))
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"errors": list})
}

func (s *Server) sourceItems(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	page, err := s.sources.Items(r.Context(), u.ID, chi.URLParam(r, "id"), parseFilter(r), r.URL.Query().Get("cursor"), limit)
	if s.handleSourceErr(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// sourceEvents streams import progress as Server-Sent Events until the run finishes.
func (s *Server) sourceEvents(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	id := chi.URLParam(r, "id")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "server", "streaming unsupported")
		return
	}
	p, err := s.sources.Progress(r.Context(), u.ID, id)
	if s.handleSourceErr(w, err) {
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	var last []byte
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		b, _ := json.Marshal(p)
		if string(b) != string(last) {
			fmt.Fprintf(w, "event: progress\ndata: %s\n\n", b)
			last = b
		} else {
			fmt.Fprint(w, ": ping\n\n") // keeps proxies from closing the connection
		}
		flusher.Flush()
		if !p.Active() {
			fmt.Fprint(w, "event: done\ndata: {}\n\n")
			flusher.Flush()
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
		if p, err = s.sources.Progress(r.Context(), u.ID, id); err != nil {
			return
		}
	}
}

// ---------- helpers ----------

func (s *Server) requireUser(w http.ResponseWriter, r *http.Request) *authUser {
	u := currentUser(r)
	if u == nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "please sign in")
		return nil
	}
	return u
}

func (s *Server) handleSourceErr(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sources.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "folder not found")
	} else {
		s.serverError(w, err)
	}
	return true
}

func (s *Server) serverError(w http.ResponseWriter, err error) {
	slog.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "server", "something went wrong")
}

// syncSource re-reads the folder in Drive (the "Refresh" button / auto-refresh).
func (s *Server) syncSource(w http.ResponseWriter, r *http.Request) {
	u := s.requireUser(w, r)
	if u == nil {
		return
	}
	run, err := s.sources.Sync(r.Context(), u.ID, chi.URLParam(r, "id"))
	if errors.Is(err, sources.ErrBusy) {
		writeError(w, http.StatusConflict, "busy", err.Error())
		return
	}
	if s.handleSourceErr(w, err) {
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"run": run})
}
