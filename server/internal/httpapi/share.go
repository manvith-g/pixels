package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"pixels/server/internal/albums"
	"pixels/server/internal/drive"
)

// Public share-link endpoints: no account needed. Every request re-validates the token,
// so revoking or expiring a link takes effect immediately, and only photos in that album
// can be reached through it.
func (s *Server) shareRoutes(r chi.Router) {
	r.Get("/s/{token}", s.publicAlbum)
	r.Get("/s/{token}/media/{id}/thumb/{size}", s.publicThumb)
	r.Get("/s/{token}/media/{id}/original", s.publicOriginal)
	r.Get("/s/{token}/media/{id}/large", s.publicLarge)
	r.Post("/s/{token}/download", s.publicDownload)
}

func (s *Server) resolveShare(w http.ResponseWriter, r *http.Request) *albums.Public {
	p, err := s.albums.ResolveShare(r.Context(), chi.URLParam(r, "token"))
	if errors.Is(err, albums.ErrShareGone) {
		writeError(w, http.StatusNotFound, "link_gone", "This link has expired or was turned off by its owner.")
		return nil
	}
	if err != nil {
		s.serverError(w, err)
		return nil
	}
	return p
}

func (s *Server) publicAlbum(w http.ResponseWriter, r *http.Request) {
	p := s.resolveShare(w, r)
	if p == nil {
		return
	}
	items, err := s.albums.Items(r.Context(), p.AlbumID, "")
	if err != nil {
		s.serverError(w, err)
		return
	}
	s.albums.CountView(r.Context(), chi.URLParam(r, "token"))
	writeJSON(w, http.StatusOK, map[string]any{"album": p, "items": items})
}

// inAlbum checks the photo belongs to the shared album and returns the Drive client that
// can read it: the folder recorded when it was added, else any of the owner's folders
// containing it, else the public key.
func (s *Server) inAlbum(ctx context.Context, p *albums.Public, fileID string) (*drive.Client, bool) {
	var sourceID *string
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(ai.source_id,
			(SELECT si.source_id FROM source_items si JOIN sources src ON src.id = si.source_id
			 WHERE si.file_id = ai.file_id AND src.user_id = $3 LIMIT 1))
		FROM album_items ai WHERE ai.album_id = $1 AND ai.file_id = $2`,
		p.AlbumID, fileID, p.OwnerID).Scan(&sourceID)
	if err != nil {
		return nil, false
	}
	if sourceID == nil {
		return s.publicDrive, true
	}
	client, err := s.driveFor(ctx, *sourceID)
	if err != nil {
		return nil, false
	}
	return client, true
}

func (s *Server) publicThumb(w http.ResponseWriter, r *http.Request) {
	p := s.resolveShare(w, r)
	if p == nil {
		return
	}
	var ok bool
	if err := s.pool.QueryRow(r.Context(), `SELECT true FROM album_items WHERE album_id = $1 AND file_id = $2`,
		p.AlbumID, chi.URLParam(r, "id")).Scan(&ok); err != nil {
		writeError(w, http.StatusNotFound, "not_found", "photo not found")
		return
	}
	s.serveThumb(w, r, chi.URLParam(r, "id"), chi.URLParam(r, "size"))
}

// publicOriginal streams the original (needed to play videos). Saving the file
// (?download=1) is only allowed when the owner enabled downloads.
func (s *Server) publicOriginal(w http.ResponseWriter, r *http.Request) {
	p := s.resolveShare(w, r)
	if p == nil {
		return
	}
	fileID := chi.URLParam(r, "id")
	client, ok := s.inAlbum(r.Context(), p, fileID)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "photo not found")
		return
	}
	s.streamOriginal(w, r, fileID, client, p.AllowDownload)
}

// publicLarge serves the zoom image for a photo in the shared album. Allowed even with
// downloads off: it's what the viewer shows when zooming in.
func (s *Server) publicLarge(w http.ResponseWriter, r *http.Request) {
	p := s.resolveShare(w, r)
	if p == nil {
		return
	}
	fileID := chi.URLParam(r, "id")
	var member bool
	if err := s.pool.QueryRow(r.Context(), `SELECT true FROM album_items WHERE album_id = $1 AND file_id = $2`,
		p.AlbumID, fileID).Scan(&member); err != nil {
		writeError(w, http.StatusNotFound, "not_found", "photo not found")
		return
	}
	client, _ := s.inAlbum(r.Context(), p, fileID) // nil = no credential: serves the preview
	s.streamLarge(w, r, fileID, client)
}

func (s *Server) publicDownload(w http.ResponseWriter, r *http.Request) {
	p := s.resolveShare(w, r)
	if p == nil {
		return
	}
	if !p.AllowDownload {
		writeError(w, http.StatusForbidden, "downloads_off", "downloads are turned off for this album")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": newDownload(downloadReq{
		public: true, albumID: p.AlbumID, ownerID: p.OwnerID, name: p.Title,
	})})
}
