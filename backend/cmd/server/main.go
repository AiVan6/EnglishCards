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
	"englishcards/internal/bot"
	"englishcards/internal/config"
	"englishcards/internal/db"
	"englishcards/internal/httpx"
	"englishcards/internal/profile"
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

	users := &profile.Store{Pool: pool}
	studySvc := &study.Service{Pool: pool}
	authMW := auth.Middleware{
		BotToken:  cfg.BotToken,
		MaxAge:    cfg.InitDataTTL,
		DevMode:   cfg.DevMode,
		DevUserID: cfg.DevUserID,
		Save:      users.Upsert,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "db unavailable")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	(&words.Handler{Pool: pool}).Register(mux, authMW.Wrap)
	(&study.Handler{Svc: studySvc}).Register(mux, authMW.Wrap)
	(&profile.Handler{Store: users, Study: studySvc}).Register(mux, authMW.Wrap)

	if cfg.BotToken != "" {
		b := &bot.Bot{
			API:       bot.NewClient(cfg.BotToken, cfg.TelegramAPI),
			Pool:      pool,
			Study:     studySvc,
			SaveUser:  users.Upsert,
			WebAppURL: cfg.WebAppURL,
		}
		b.Setup(ctx)
		go b.RunPolling(ctx)
		go b.RunReminders(ctx)
		log.Printf("bot started")
	} else {
		log.Printf("BOT_TOKEN is empty: bot and reminders are disabled")
	}
	if cfg.DevMode {
		log.Printf("WARNING: APP_ENV=dev — requests without Telegram initData are accepted as user %d", cfg.DevUserID)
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
