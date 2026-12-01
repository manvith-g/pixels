// Package httpapi exposes the JSON API used by the React app.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"pixels/server/internal/albums"
	"pixels/server/internal/auth"
	"pixels/server/internal/config"
	"pixels/server/internal/drive"
	"pixels/server/internal/sources"
	"pixels/server/internal/storage"
)

// Deps are the services the HTTP layer needs.
type Deps struct {
	Config      *config.Config
	Pool        *pgxpool.Pool
	Auth        *auth.Service
	Sources     *sources.Service
	Albums      *albums.Service
	Store       storage.Store
	PublicDrive *drive.Client
	Queue       *river.Client[pgx.Tx]
	// DriveFor returns the Drive client that can read a source (public key or owner token).
	DriveFor func(ctx context.Context, sourceID string) (*drive.Client, error)
}

type Server struct {
	cfg         *config.Config
	pool        *pgxpool.Pool
	auth        *auth.Service
	sources     *sources.Service
	albums      *albums.Service
	store       storage.Store
	publicDrive *drive.Client
	queue       *river.Client[pgx.Tx]
	driveFor    func(ctx context.Context, sourceID string) (*drive.Client, error)
}

func New(d Deps) *Server {
	return &Server{
		cfg: d.Config, pool: d.Pool, auth: d.Auth, sources: d.Sources, albums: d.Albums,
		store: d.Store, publicDrive: d.PublicDrive, queue: d.Queue, driveFor: d.DriveFor,
	}
}

func (s *Server) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)
	r.Use(s.loadUser, requireJSONForWrites)

	// Health check for the host (e.g. Railway's healthcheck path). Same as /api/health.
	r.Get("/health", s.health)

	r.Route("/api", func(r chi.Router) {
		// Per-visitor (IP) limits. Generous overall: one gallery page loads hundreds of
		// thumbnails. Tighter on sign-in, which calls Google.
		r.Use(httprate.LimitByIP(3000, time.Minute))
		authLimit := httprate.LimitByIP(30, time.Minute)

		r.Get("/health", s.health)

		r.With(authLimit).Get("/auth/google/start", s.auth.Start)
		r.With(authLimit).Get("/auth/google/callback", s.auth.Callback)
		r.Post("/auth/logout", s.logout)
		r.Get("/me", s.me)

		s.sourceRoutes(r)
		s.mediaRoutes(r)
		s.organizeRoutes(r)
		s.downloadRoutes(r)
		s.albumRoutes(r)
		s.shareRoutes(r)
		s.accountRoutes(r)
	})
	return r
}

// ---------- middleware ----------

type ctxKey int

const userKey ctxKey = 0

// loadUser attaches the session's user (if any) to the request context.
func (s *Server) loadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := s.auth.UserFromRequest(r)
		if err != nil {
			slog.Error("load session", "err", err)
		}
		if u != nil {
			r = r.WithContext(context.WithValue(r.Context(), userKey, u))
		}
		next.ServeHTTP(w, r)
	})
}

type authUser = auth.User

func currentUser(r *http.Request) *auth.User {
	u, _ := r.Context().Value(userKey).(*auth.User)
	return u
}

// requireJSONForWrites is our CSRF defence: cross-site HTML forms cannot send
// application/json without a CORS preflight, which we never allow.
func requireJSONForWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if mt != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, "bad_content_type", "requests must be JSON")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ---------- handlers ----------

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	dbOK := s.pool.Ping(ctx) == nil
	status := http.StatusOK
	if !dbOK {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, map[string]any{"ok": dbOK, "database": dbOK})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"user": currentUser(r)})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.Logout(w, r); err != nil {
		writeError(w, http.StatusInternalServerError, "server", "could not sign out")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}
