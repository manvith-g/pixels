// Package config loads settings from environment variables (and a .env file in dev).
package config

import (
	"errors"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	AppURL             string
	APIAddr            string
	DatabaseURL        string
	GoogleAPIKey       string
	GoogleClientID     string
	GoogleClientSecret string
	OAuthRedirectURL   string
	TokenEncKey        string
	StorageDriver      string
	StorageDir         string
}

// Load reads .env (from the server dir or repo root) if present, then the environment.
func Load() (*Config, error) {
	_ = godotenv.Load(".env")    // missing file is fine
	_ = godotenv.Load("../.env") // repo root when running from server/

	c := &Config{
		AppURL:             get("APP_URL", "http://localhost:5173"),
		APIAddr:            get("API_ADDR", listenAddr()),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		GoogleAPIKey:       os.Getenv("GOOGLE_API_KEY"),
		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		OAuthRedirectURL:   get("OAUTH_REDIRECT_URL", "http://localhost:8080/api/auth/google/callback"),
		TokenEncKey:        os.Getenv("TOKEN_ENC_KEY"),
		StorageDriver:      get("STORAGE_DRIVER", "local"),
		StorageDir:         get("STORAGE_DIR", "./data/thumbs"),
	}
	if c.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is not set: copy .env.example to .env and add your Neon connection string")
	}
	return c, nil
}

// listenAddr uses PORT when the host provides one (Railway, Render, Heroku), else :8080.
func listenAddr() string {
	if p := os.Getenv("PORT"); p != "" {
		return ":" + p
	}
	return ":8080"
}

func get(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
