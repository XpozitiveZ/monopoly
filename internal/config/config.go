package config

import (
	"log"
	"os"
	"time"
)

type Config struct {
	DatabaseURL   string
	Origin        string
	SecureCookie  bool
	Addr          string
	AccessSecret  []byte
	RefreshSecret []byte
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
}

func Load() Config {
	cfg := Config{
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		Origin:       env("FRONTEND_ORIGIN", "http://localhost:5173"),
		SecureCookie: env("COOKIE_SECURE", "true") != "false",
		Addr:         env("ADDR", ":8080"),
		AccessTTL:    dur("ACCESS_TTL", 15*time.Minute),
		RefreshTTL:   dur("REFRESH_TTL", 30*24*time.Hour),
	}
	if os.Getenv("JWT_ACCESS_SECRET") != "" || os.Getenv("JWT_REFRESH_SECRET") != "" {
		cfg.AccessSecret = []byte(must("JWT_ACCESS_SECRET"))
		cfg.RefreshSecret = []byte(must("JWT_REFRESH_SECRET"))
	}
	return cfg
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func must(k string) string {
	v := os.Getenv(k)
	if len(v) < 32 {
		log.Fatalf("%s должен быть задан и быть не короче 32 символов", k)
	}
	return v
}

func dur(k string, def time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			log.Fatalf("%s: %v", k, err)
		}
		return d
	}
	return def
}
