package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string

	// AuthSecret signs access tokens. Generated and stored in the DB when empty.
	AuthSecret string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	// CookieSecure sets the Secure flag on the refresh cookie (requires HTTPS).
	// On by default; APP_ENV=dev turns it off for plain-http local development.
	CookieSecure bool

	// Sign-in with Telegram (optional): the bot whose domain is set in @BotFather (/setdomain).
	BotToken    string
	BotUsername string // optional, learned via getMe when empty
	TelegramAPI string // optional Bot API base URL (tests / local Bot API server)

	// Web Push. Keys are generated and stored in the DB when empty.
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	VAPIDSubject    string // mailto: or https: contact required by push services
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:        getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		AuthSecret:      os.Getenv("AUTH_SECRET"),
		AccessTTL:       15 * time.Minute,
		RefreshTTL:      30 * 24 * time.Hour,
		CookieSecure:    os.Getenv("APP_ENV") != "dev",
		BotToken:        os.Getenv("BOT_TOKEN"),
		BotUsername:     strings.TrimPrefix(os.Getenv("BOT_USERNAME"), "@"),
		TelegramAPI:     os.Getenv("TELEGRAM_API_URL"),
		VAPIDPublicKey:  os.Getenv("VAPID_PUBLIC_KEY"),
		VAPIDPrivateKey: os.Getenv("VAPID_PRIVATE_KEY"),
		VAPIDSubject:    getenv("VAPID_SUBJECT", "mailto:admin@example.com"),
	}
	if v := os.Getenv("COOKIE_SECURE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return cfg, errors.New("COOKIE_SECURE must be true or false")
		}
		cfg.CookieSecure = b
	}
	if cfg.DatabaseURL == "" {
		return cfg, errors.New("DATABASE_URL is required")
	}
	if (cfg.VAPIDPublicKey == "") != (cfg.VAPIDPrivateKey == "") {
		return cfg, errors.New("set both VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY, or neither")
	}
	return cfg, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
