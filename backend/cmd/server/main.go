package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"englishcards/internal/auth"
	"englishcards/internal/config"
	"englishcards/internal/db"
	"englishcards/internal/httpx"
	"englishcards/internal/profile"
	"englishcards/internal/push"
	"englishcards/internal/reminders"
	"englishcards/internal/study"
	"englishcards/internal/words"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	secret := cfg.AuthSecret
	if secret == "" {
		if secret, err = db.Secret(ctx, pool, "auth_secret", auth.GenerateSecret); err != nil {
			log.Fatalf("auth secret: %v", err)
		}
	}
	keys := auth.NewKeys(secret)

	authSvc := &auth.Service{
		Pool:       pool,
		Keys:       keys,
		AccessTTL:  cfg.AccessTTL,
		RefreshTTL: cfg.RefreshTTL,
		InitUser:   profile.InitUser,

		TelegramToken: cfg.BotToken,
	}
	authSvc.SetTelegramBotName(cfg.BotUsername)
	authMW := auth.Middleware{Keys: keys}

	pushSvc := &push.Service{Pool: pool, Subject: cfg.VAPIDSubject, HTTP: &http.Client{Timeout: 15 * time.Second}}
	if err := pushSvc.LoadKeys(ctx, cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey); err != nil {
		log.Fatalf("vapid keys: %v", err)
	}
	studySvc := &study.Service{Pool: pool}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "db unavailable")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	(&auth.Handler{Svc: authSvc, CookieSecure: cfg.CookieSecure}).Register(mux)
	(&words.Handler{Pool: pool}).Register(mux, authMW.Wrap)
	(&study.Handler{Svc: studySvc}).Register(mux, authMW.Wrap)
	(&profile.Handler{Pool: pool, Study: studySvc}).Register(mux, authMW.Wrap)
	(&push.Handler{Svc: pushSvc}).Register(mux, authMW.Wrap)

	go authSvc.RunCleanup(ctx)
	go (&reminders.Scheduler{Pool: pool, Study: studySvc, Push: pushSvc}).Run(ctx)

	switch {
	case cfg.BotToken == "":
		log.Printf("BOT_TOKEN is empty: sign-in with Telegram is disabled")
	case cfg.BotUsername == "":
		go authSvc.ResolveTelegramBotName(ctx, cfg.TelegramAPI)
	}
	if !cfg.CookieSecure {
		log.Printf("WARNING: the refresh cookie is sent over plain http (APP_ENV=dev); use only for local development")
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	log.Printf("listening on %s", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		if r.URL.Path != "/api/health" {
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
		}
	})
}
