package config

import (
	"errors"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	BotToken    string
	WebAppURL   string
	TelegramAPI string // optional Bot API base URL (for tests / local Bot API server)
	// DevMode allows requests without Telegram initData (they are treated as DevUserID).
	// Only for local development in a regular browser.
	DevMode     bool
	DevUserID   int64
	InitDataTTL time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:    getenv("HTTP_ADDR", ":8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		BotToken:    os.Getenv("BOT_TOKEN"),
		WebAppURL:   os.Getenv("WEBAPP_URL"),
		TelegramAPI: os.Getenv("TELEGRAM_API_URL"),
		DevMode:     os.Getenv("APP_ENV") == "dev",
		DevUserID:   1,
		InitDataTTL: 24 * time.Hour,
	}
	if v := os.Getenv("DEV_USER_ID"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return cfg, errors.New("DEV_USER_ID must be an integer")
		}
		cfg.DevUserID = id
	}
	if cfg.DatabaseURL == "" {
		return cfg, errors.New("DATABASE_URL is required")
	}
	if cfg.BotToken == "" && !cfg.DevMode {
		return cfg, errors.New("BOT_TOKEN is required (or set APP_ENV=dev for local development)")
	}
	return cfg, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
