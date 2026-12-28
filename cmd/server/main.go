package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"monopoly/internal/accounts"
	"monopoly/internal/auth"
	"monopoly/internal/config"
	"monopoly/internal/httpx"
	"monopoly/internal/lobby"
	"monopoly/internal/store"
)

func cors(origin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Add("Vary", "Origin")
		if got := r.Header.Get("Origin"); got != "" {
			if got != origin {
				http.Error(w, "Origin not allowed", 403)
				return
			}
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
		}
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Last-Event-ID")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Docker can start the API before the database has registered its DNS name.
// Retry connections, not schema errors, and stop promptly on shutdown.
func waitForDatabase(ctx context.Context, db *sql.DB) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	for {
		attempt, done := context.WithTimeout(ctx, 3*time.Second)
		err := db.PingContext(attempt)
		done()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Second):
		}
	}
}

func main() {
	err := godotenv.Load(".env")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	cfg := config.Load()
	mux := http.NewServeMux()
	var database *sql.DB
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if database != nil {
			check, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if database.PingContext(check) != nil {
				httpx.JSON(w, 503, map[string]string{"status": "database unavailable"})
				return
			}
		}
		httpx.JSON(w, 200, map[string]string{"status": "ok"})
	})
	if len(cfg.AccessSecret) > 0 {
		st := store.New()
		mgr := auth.NewManager(cfg, st)
		ah := &auth.Handlers{M: mgr, St: st}
		mux.HandleFunc("POST /api/auth/register", ah.Register)
		mux.HandleFunc("POST /api/auth/login", ah.Login)
		mux.HandleFunc("POST /api/auth/refresh", ah.Refresh)
		mux.HandleFunc("POST /api/auth/logout", ah.Logout)
		mux.Handle("GET /api/me", mgr.Middleware(http.HandlerFunc(ah.Me)))
	}
	if cfg.DatabaseURL != "" {
		db, err := sql.Open("postgres", cfg.DatabaseURL)
		if err != nil {
			log.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(15)
		if err = waitForDatabase(ctx, db); err != nil {
			log.Fatal(err)
		}
		database = db
		var send func(string, string) error
		if addr := os.Getenv("SMTP_ADDR"); addr != "" {
			send = accounts.SMTP(addr, os.Getenv("SMTP_FROM"), os.Getenv("SMTP_USER"), os.Getenv("SMTP_PASSWORD"), cfg.Origin)
		}
		initCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		api, err := accounts.New(initCtx, db, cfg.SecureCookie, send)
		cancel()
		if err != nil {
			log.Fatal(err)
		}
		if err := api.ConfigureOAuth(cfg.Origin); err != nil {
			log.Fatal(err)
		}
		go api.PurgeOAuth(ctx)
		rooms, err := lobby.New(ctx, db, api.SessionID)
		if err != nil {
			log.Fatal(err)
		}
		rooms.Routes(mux)
		if err := rooms.Listen(ctx, cfg.DatabaseURL); err != nil {
			log.Fatal(err)
		}
		go rooms.Run(ctx)
		mux.Handle("/api/v1/", api.Handler())
	} else if len(cfg.AccessSecret) == 0 {
		log.Fatal("DATABASE_URL is required")
	} else {
		log.Print("DATABASE_URL not configured: legacy JWT routes only")
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           cors(cfg.Origin, logging(mux)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shCtx)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}
