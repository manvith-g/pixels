// Package auth handles Google sign-in, sessions and guest users.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"pixels/server/internal/config"
	"pixels/server/internal/crypto"
)

const (
	SessionCookie = "pv_session"
	stateCookie   = "pv_oauth_state"
	returnCookie  = "pv_oauth_return"
	sessionTTL    = 30 * 24 * time.Hour

	// DriveScope is read-only access to the user's Drive (requested only when needed).
	DriveScope = "https://www.googleapis.com/auth/drive.readonly"
)

var baseScopes = []string{"openid", "email", "profile"}

type User struct {
	ID             string  `json:"id"`
	Email          *string `json:"email"`
	Name           string  `json:"name"`
	AvatarURL      string  `json:"avatarUrl"`
	IsGuest        bool    `json:"isGuest"`
	HasDriveAccess bool    `json:"hasDriveAccess"`
}

type Service struct {
	pool   *pgxpool.Pool
	oauth  *oauth2.Config
	sealer *crypto.Sealer
	appURL string
	secure bool
}

func New(cfg *config.Config, pool *pgxpool.Pool) (*Service, error) {
	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" {
		return nil, errors.New("GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET must be set")
	}
	sealer, err := crypto.NewSealer(cfg.TokenEncKey)
	if err != nil {
		return nil, err
	}
	return &Service{
		pool: pool,
		oauth: &oauth2.Config{
			ClientID:     cfg.GoogleClientID,
			ClientSecret: cfg.GoogleClientSecret,
			Endpoint:     google.Endpoint,
			RedirectURL:  cfg.OAuthRedirectURL,
		},
		sealer: sealer,
		appURL: strings.TrimRight(cfg.AppURL, "/"),
		secure: strings.HasPrefix(cfg.AppURL, "https://"),
	}, nil
}

// ---------- sessions ----------

// UserFromRequest returns the signed-in (or guest) user, or nil if there is no valid session.
func (s *Service) UserFromRequest(r *http.Request) (*User, error) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return nil, nil
	}
	hash := sha256.Sum256(raw)

	var u User
	err = s.pool.QueryRow(r.Context(), `
		SELECT u.id, u.email, u.name, u.avatar_url, u.is_guest,
		       COALESCE(gc.refresh_token_enc IS NOT NULL AND $2 = ANY(gc.scopes), false)
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN google_credentials gc ON gc.user_id = u.id
		WHERE s.id_hash = $1 AND s.expires_at > now()`,
		hash[:], DriveScope,
	).Scan(&u.ID, &u.Email, &u.Name, &u.AvatarURL, &u.IsGuest, &u.HasDriveAccess)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// EnsureUser returns the current user, creating a guest user + session if there is none.
// Used when someone opens a public folder without signing in.
func (s *Service) EnsureUser(w http.ResponseWriter, r *http.Request) (*User, error) {
	u, err := s.UserFromRequest(r)
	if err != nil || u != nil {
		return u, err
	}
	var id string
	if err := s.pool.QueryRow(r.Context(),
		`INSERT INTO users (is_guest) VALUES (true) RETURNING id`).Scan(&id); err != nil {
		return nil, err
	}
	if err := s.createSession(r.Context(), w, id); err != nil {
		return nil, err
	}
	return &User{ID: id, IsGuest: true}, nil
}

func (s *Service) createSession(ctx context.Context, w http.ResponseWriter, userID string) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	hash := sha256.Sum256(raw)
	expires := time.Now().Add(sessionTTL)
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO sessions (id_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hash[:], userID, expires); err != nil {
		return err
	}
	s.setCookie(w, SessionCookie, base64.RawURLEncoding.EncodeToString(raw), sessionTTL)
	return nil
}

// Logout deletes the current session.
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(SessionCookie); err == nil {
		if raw, err := base64.RawURLEncoding.DecodeString(c.Value); err == nil {
			hash := sha256.Sum256(raw)
			if _, err := s.pool.Exec(r.Context(), `DELETE FROM sessions WHERE id_hash = $1`, hash[:]); err != nil {
				return err
			}
		}
	}
	s.setCookie(w, SessionCookie, "", -1)
	return nil
}

func (s *Service) setCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	c := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
	}
	if ttl < 0 {
		c.MaxAge = -1
	} else {
		c.MaxAge = int(ttl.Seconds())
	}
	http.SetCookie(w, c)
}

// ---------- Google OAuth ----------

// Start redirects to Google's consent screen. ?scope=drive also asks for Drive read access.
// ?return_to=/path is where the user lands afterwards.
func (s *Service) Start(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	state := randomString(24)
	s.setCookie(w, stateCookie, state, 10*time.Minute)
	s.setCookie(w, returnCookie, url.QueryEscape(safeReturn(q.Get("return_to"))), 10*time.Minute)

	c := *s.oauth
	c.Scopes = append([]string{}, baseScopes...)
	opts := []oauth2.AuthCodeOption{
		oauth2.SetAuthURLParam("include_granted_scopes", "true"),
		oauth2.SetAuthURLParam("prompt", "select_account"),
	}
	if q.Get("scope") == "drive" {
		c.Scopes = append(c.Scopes, DriveScope)
		// offline + consent guarantees a refresh token so imports/syncs work later.
		opts = append(opts, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent"))
	}
	http.Redirect(w, r, c.AuthCodeURL(state, opts...), http.StatusFound)
}

// Callback handles Google's redirect back, signs the user in and redirects into the app.
func (s *Service) Callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ret := "/"
	if c, err := r.Cookie(returnCookie); err == nil {
		if v, err := url.QueryUnescape(c.Value); err == nil {
			ret = safeReturn(v)
		}
	}
	s.setCookie(w, returnCookie, "", -1)
	fail := func(code string) {
		sep := "?"
		if strings.Contains(ret, "?") {
			sep = "&"
		}
		http.Redirect(w, r, s.appURL+ret+sep+"auth_error="+code, http.StatusFound)
	}

	stateC, err := r.Cookie(stateCookie)
	s.setCookie(w, stateCookie, "", -1)
	if q.Get("error") != "" {
		fail("denied")
		return
	}
	if err != nil || stateC.Value == "" || stateC.Value != q.Get("state") {
		fail("state")
		return
	}

	tok, err := s.oauth.Exchange(r.Context(), q.Get("code"))
	if err != nil {
		fail("exchange")
		return
	}
	info, err := s.fetchUserInfo(r.Context(), tok)
	if err != nil {
		fail("userinfo")
		return
	}
	var scopes []string
	if sc, ok := tok.Extra("scope").(string); ok {
		scopes = strings.Fields(sc)
	}

	current, _ := s.UserFromRequest(r)
	userID, err := s.upsertGoogleUser(r.Context(), info, tok.RefreshToken, scopes, current)
	if err != nil {
		fail("server")
		return
	}
	if current == nil || current.ID != userID {
		if current != nil {
			_ = s.Logout(w, r) // guest session was merged away
		}
		if err := s.createSession(r.Context(), w, userID); err != nil {
			fail("server")
			return
		}
	}
	http.Redirect(w, r, s.appURL+ret, http.StatusFound)
}

type googleUser struct {
	Sub     string `json:"sub"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

func (s *Service) fetchUserInfo(ctx context.Context, tok *oauth2.Token) (*googleUser, error) {
	resp, err := s.oauth.Client(ctx, tok).Get("https://openidconnect.googleapis.com/v1/userinfo")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("userinfo: status %d", resp.StatusCode)
	}
	var u googleUser
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return nil, err
	}
	if u.Sub == "" {
		return nil, errors.New("userinfo: missing sub")
	}
	return &u, nil
}

// upsertGoogleUser finds or creates the account for this Google identity. A current guest
// user is upgraded in place, or merged into the existing account.
func (s *Service) upsertGoogleUser(ctx context.Context, g *googleUser, refreshToken string, scopes []string, current *User) (string, error) {
	var sealed []byte
	if refreshToken != "" {
		var err error
		if sealed, err = s.sealer.Seal([]byte(refreshToken)); err != nil {
			return "", err
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var userID string
	err = tx.QueryRow(ctx, `SELECT user_id FROM google_credentials WHERE google_sub = $1`, g.Sub).Scan(&userID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// Same email but no credential row (shouldn't normally happen): reuse that user.
		err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, g.Email).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			if current != nil && current.IsGuest {
				userID = current.ID // upgrade guest in place
			} else {
				if err := tx.QueryRow(ctx, `INSERT INTO users DEFAULT VALUES RETURNING id`).Scan(&userID); err != nil {
					return "", err
				}
			}
		} else if err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	}

	if current != nil && current.IsGuest && current.ID != userID {
		if err := mergeGuest(ctx, tx, current.ID, userID); err != nil {
			return "", err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE users SET email = $2, name = $3, avatar_url = $4, is_guest = false WHERE id = $1`,
		userID, g.Email, g.Name, g.Picture); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO google_credentials (user_id, google_sub, refresh_token_enc, scopes)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id) DO UPDATE SET
			refresh_token_enc = COALESCE(EXCLUDED.refresh_token_enc, google_credentials.refresh_token_enc),
			scopes = (SELECT ARRAY(SELECT DISTINCT unnest(google_credentials.scopes || EXCLUDED.scopes))),
			updated_at = now()`,
		userID, g.Sub, sealed, scopes); err != nil {
		return "", err
	}
	return userID, tx.Commit(ctx)
}

// mergeGuest moves a guest's folders, favorites and albums to the target account.
func mergeGuest(ctx context.Context, tx pgx.Tx, guestID, targetID string) error {
	stmts := []string{
		// Album items pointing at a guest folder the target also has: repoint to the target's copy.
		`UPDATE album_items ai SET source_id = t.id
		   FROM sources g JOIN sources t ON t.drive_folder_id = g.drive_folder_id AND t.user_id = $2
		  WHERE ai.source_id = g.id AND g.user_id = $1`,
		`DELETE FROM sources g WHERE g.user_id = $1
		   AND EXISTS (SELECT 1 FROM sources t WHERE t.user_id = $2 AND t.drive_folder_id = g.drive_folder_id)`,
		`UPDATE sources SET user_id = $2 WHERE user_id = $1`,
		`INSERT INTO favorites (user_id, file_id, created_at)
		   SELECT $2, file_id, created_at FROM favorites WHERE user_id = $1
		 ON CONFLICT DO NOTHING`,
		`UPDATE albums SET user_id = $2 WHERE user_id = $1`,
		`DELETE FROM users WHERE id = $1`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(ctx, q, guestID, targetID); err != nil {
			return fmt.Errorf("merge guest: %w", err)
		}
	}
	return nil
}

// ---------- helpers ----------

// safeReturn only allows same-site relative paths, preventing open redirects.
func safeReturn(p string) string {
	if p == "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") {
		return "/"
	}
	return p
}

func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
