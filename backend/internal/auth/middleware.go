package auth

import (
	"context"
	"net/http"
	"strings"
	"time"

	"englishcards/internal/httpx"
)

type ctxKey struct{}

type Middleware struct {
	Keys Keys
}

// Wrap authenticates the request using "Authorization: Bearer <access token>".
// A 401 tells the client to refresh the token and retry.
func (m Middleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			httpx.Error(w, http.StatusUnauthorized, "Требуется вход")
			return
		}
		userID, err := m.Keys.ParseAccess(token, time.Now())
		if err != nil {
			httpx.Error(w, http.StatusUnauthorized, "Требуется вход")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, userID)))
	})
}

// UserID returns the authenticated user id.
func UserID(ctx context.Context) int64 {
	id, _ := ctx.Value(ctxKey{}).(int64)
	return id
}
