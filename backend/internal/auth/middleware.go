package auth

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"englishcards/internal/httpx"
)

type ctxKey struct{}

// UserSaver creates or refreshes the user record for every authenticated request.
type UserSaver func(ctx context.Context, u TGUser) error

type Middleware struct {
	BotToken  string
	MaxAge    time.Duration
	DevMode   bool
	DevUserID int64
	Save      UserSaver
}

// Wrap authenticates the request using "Authorization: tma <initData>".
func (m Middleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		initData, hasData := strings.CutPrefix(header, "tma ")

		var user TGUser
		switch {
		case hasData && initData != "":
			u, err := ValidateInitData(initData, m.BotToken, m.MaxAge, time.Now())
			if err != nil {
				log.Printf("auth failed: %v", err)
				httpx.Error(w, http.StatusUnauthorized, "Не удалось подтвердить авторизацию Telegram. Откройте приложение заново.")
				return
			}
			user = u
		case m.DevMode:
			user = TGUser{ID: m.DevUserID, FirstName: "Разработчик"}
		default:
			httpx.Error(w, http.StatusUnauthorized, "Откройте приложение через Telegram")
			return
		}

		if err := m.Save(r.Context(), user); err != nil {
			httpx.Internal(w, err)
			return
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, user.ID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// UserID returns the authenticated Telegram user id.
func UserID(ctx context.Context) int64 {
	id, _ := ctx.Value(ctxKey{}).(int64)
	return id
}
