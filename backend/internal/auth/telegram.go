package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"englishcards/internal/httpx"
)

// Sign-in with the Telegram Login Widget: https://core.telegram.org/widgets/login
// The widget redirects back with the user's fields and a hash signed with the bot token.

// TelegramMaxAge limits how old a widget login may be (the data arrives right after the redirect).
const TelegramMaxAge = 10 * time.Minute

var widgetFields = map[string]bool{
	"id": true, "first_name": true, "last_name": true, "username": true,
	"photo_url": true, "auth_date": true, "hash": true,
}

type TelegramUser struct {
	ID        int64
	FirstName string
	LastName  string
	Username  string
}

var errTelegramData = &UserError{Status: 400, Message: "Не удалось подтвердить вход через Telegram. Попробуйте ещё раз."}

// ValidateTelegramLogin checks the widget signature and freshness.
func ValidateTelegramLogin(data map[string]string, botToken string, maxAge time.Duration, now time.Time) (TelegramUser, error) {
	hash := data["hash"]
	if hash == "" || botToken == "" {
		return TelegramUser{}, errTelegramData
	}
	pairs := make([]string, 0, len(data))
	for k, v := range data {
		if !widgetFields[k] {
			return TelegramUser{}, errTelegramData
		}
		if k != "hash" {
			pairs = append(pairs, k+"="+v)
		}
	}
	sort.Strings(pairs)
	secret := sha256.Sum256([]byte(botToken))
	expected := hex.EncodeToString(hmacSHA256(secret[:], []byte(strings.Join(pairs, "\n"))))
	if !hmac.Equal([]byte(expected), []byte(hash)) {
		return TelegramUser{}, errTelegramData
	}

	authDate, err := strconv.ParseInt(data["auth_date"], 10, 64)
	if err != nil {
		return TelegramUser{}, errTelegramData
	}
	if age := now.Sub(time.Unix(authDate, 0)); age > maxAge || age < -time.Minute {
		return TelegramUser{}, &UserError{Status: 400, Message: "Данные входа через Telegram устарели. Попробуйте ещё раз."}
	}
	id, err := strconv.ParseInt(data["id"], 10, 64)
	if err != nil || id <= 0 {
		return TelegramUser{}, errTelegramData
	}
	return TelegramUser{ID: id, FirstName: data["first_name"], LastName: data["last_name"], Username: data["username"]}, nil
}

// LoginTelegram signs in the account of this Telegram user, creating one on the first sign-in.
// Telegram accounts are separate from login/password accounts.
func (s *Service) LoginTelegram(ctx context.Context, data map[string]string, userAgent string, now time.Time) (Tokens, bool, error) {
	tg, err := ValidateTelegramLogin(data, s.TelegramToken, TelegramMaxAge, now)
	if err != nil {
		return Tokens{}, false, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Tokens{}, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var userID int64
	isNew := false
	err = tx.QueryRow(ctx, `UPDATE users SET telegram_username=$2 WHERE telegram_id=$1 RETURNING id`, tg.ID, tg.Username).
		Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		name := strings.TrimSpace(tg.FirstName + " " + tg.LastName)
		userID, err = s.createUser(ctx, tx,
			`INSERT INTO users (telegram_id, telegram_username, name) VALUES ($1, $2, $3) RETURNING id`,
			tg.ID, tg.Username, truncate(name, 60))
		if err != nil {
			return Tokens{}, false, err
		}
		isNew = true
	} else if err != nil {
		return Tokens{}, false, err
	}
	t, err := s.openSession(ctx, tx, userID, userAgent, now)
	return t, isNew, err
}

// ResolveTelegramBotName asks the Bot API for the bot's username (needed by the widget) and stores it.
// It retries until it succeeds, so a network problem at startup only delays the Telegram button.
func (s *Service) ResolveTelegramBotName(ctx context.Context, apiBase string) {
	if apiBase == "" {
		apiBase = "https://api.telegram.org"
	}
	client := &http.Client{Timeout: 15 * time.Second}
	for delay := 5 * time.Second; ; delay = min(2*delay, 5*time.Minute) {
		name, err := getMe(ctx, client, apiBase, s.TelegramToken)
		if err == nil {
			s.SetTelegramBotName(name)
			log.Printf("telegram login: bot @%s", name)
			return
		}
		log.Printf("telegram login: getMe: %v (retrying in %s)", err, delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func getMe(ctx context.Context, client *http.Client, apiBase, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/bot"+token+"/getMe", nil)
	if err != nil {
		return "", errors.New("bad Telegram API URL")
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("request failed") // the URL contains the token: do not log it
	}
	defer resp.Body.Close()
	var out struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      struct {
			Username string `json:"username"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode: %w", err)
	}
	if !out.OK || out.Result.Username == "" {
		return "", fmt.Errorf("telegram: %s", out.Description)
	}
	return out.Result.Username, nil
}

// --- HTTP

func (h *Handler) authConfig(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]string{"telegram_bot": h.Svc.TelegramBotName()})
}

func (h *Handler) telegramLogin(w http.ResponseWriter, r *http.Request) {
	var data map[string]string
	if err := httpx.Decode(r, &data); err != nil || len(data) > len(widgetFields) {
		writeErr(w, errTelegramData)
		return
	}
	t, isNew, err := h.Svc.LoginTelegram(r.Context(), data, r.UserAgent(), time.Now())
	if err != nil {
		writeErr(w, err)
		return
	}
	h.writeTokens(w, t, isNew)
}
