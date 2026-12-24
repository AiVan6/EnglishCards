package auth

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"englishcards/internal/httpx"
)

// The refresh token lives in an HttpOnly cookie scoped to /api/auth:
// scripts cannot read it and it is not sent with regular API requests.
const (
	refreshCookie = "refresh_token"
	cookiePath    = "/api/auth"
)

type Handler struct {
	Svc          *Service
	CookieSecure bool
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/register", h.register)
	mux.HandleFunc("POST /api/auth/login", h.login)
	mux.HandleFunc("GET /api/auth/config", h.authConfig)
	mux.HandleFunc("POST /api/auth/telegram", h.telegramLogin)
	mux.HandleFunc("POST /api/auth/refresh", h.refresh)
	mux.HandleFunc("POST /api/auth/logout", h.logout)
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"` // seconds
	UserID      int64  `json:"user_id"`
	IsNew       bool   `json:"is_new,omitempty"`
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var token string
	if c, err := r.Cookie(refreshCookie); err == nil {
		token = c.Value
	}
	t, err := h.Svc.Refresh(r.Context(), token, time.Now())
	if errors.Is(err, ErrSessionInvalid) {
		h.clearCookie(w)
		httpx.Error(w, http.StatusUnauthorized, "Сессия истекла. Войдите снова.")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if t.RefreshToken != "" {
		h.setCookie(w, t.RefreshToken)
	}
	httpx.JSON(w, http.StatusOK, tokenResponse{AccessToken: t.AccessToken, ExpiresIn: h.expiresIn(), UserID: t.UserID})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(refreshCookie); err == nil {
		if err := h.Svc.Logout(r.Context(), c.Value); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	h.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// writeTokens sets the refresh cookie and returns the access token.
func (h *Handler) writeTokens(w http.ResponseWriter, t Tokens, isNew bool) {
	h.setCookie(w, t.RefreshToken)
	httpx.JSON(w, http.StatusOK, tokenResponse{
		AccessToken: t.AccessToken, ExpiresIn: h.expiresIn(), UserID: t.UserID, IsNew: isNew,
	})
}

func (h *Handler) expiresIn() int { return int(h.Svc.AccessTTL.Seconds()) }

func (h *Handler) setCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookie,
		Value:    token,
		Path:     cookiePath,
		MaxAge:   int(h.Svc.RefreshTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (h *Handler) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Path: cookiePath, MaxAge: -1,
		HttpOnly: true, Secure: h.CookieSecure, SameSite: http.SameSiteStrictMode,
	})
}

func writeErr(w http.ResponseWriter, err error) {
	var ue *UserError
	if !errors.As(err, &ue) {
		httpx.Internal(w, err)
		return
	}
	body := map[string]any{"error": ue.Message}
	if ue.RetryAfter > 0 {
		secs := ceilSeconds(ue.RetryAfter)
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		body["retry_after"] = secs
	}
	httpx.JSON(w, ue.Status, body)
}
