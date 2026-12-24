// Package push delivers notifications to the user's devices via the Web Push protocol.
package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5/pgxpool"

	"englishcards/internal/auth"
	"englishcards/internal/db"
	"englishcards/internal/httpx"
)

type Service struct {
	Pool       *pgxpool.Pool
	PublicKey  string
	PrivateKey string
	Subject    string // mailto:… or https://…
	HTTP       *http.Client
}

// LoadKeys uses the configured VAPID keys or generates a pair once and keeps it in the DB:
// existing subscriptions are bound to the public key, so it must not change between restarts.
func (s *Service) LoadKeys(ctx context.Context, public, private string) error {
	if public != "" {
		s.PublicKey, s.PrivateKey = public, private
		return nil
	}
	pair, err := db.Secret(ctx, s.Pool, "vapid_keys", func() (string, error) {
		priv, pub, err := webpush.GenerateVAPIDKeys()
		return pub + " " + priv, err
	})
	if err != nil {
		return err
	}
	pub, priv, ok := strings.Cut(pair, " ")
	if !ok {
		return errors.New("stored vapid_keys are malformed")
	}
	s.PublicKey, s.PrivateKey = pub, priv
	return nil
}

// Message is the JSON payload the service worker shows as a notification.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag,omitempty"`
}

// ErrNoDevices means the user has no working push subscriptions.
var ErrNoDevices = errors.New("no push subscriptions")

// SendToUser delivers the message to every subscribed device of the user.
// Subscriptions rejected as gone (404/410) are deleted. Returns nil if at least one device accepted it.
func (s *Service) SendToUser(ctx context.Context, userID int64, msg Message) error {
	rows, err := s.Pool.Query(ctx, `SELECT id, endpoint, p256dh, auth FROM push_subscriptions WHERE user_id=$1`, userID)
	if err != nil {
		return err
	}
	type sub struct {
		id int64
		webpush.Subscription
	}
	var subs []sub
	for rows.Next() {
		var x sub
		if err := rows.Scan(&x.id, &x.Endpoint, &x.Keys.P256dh, &x.Keys.Auth); err != nil {
			rows.Close()
			return err
		}
		subs = append(subs, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(subs) == 0 {
		return ErrNoDevices
	}

	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	var errs []error
	delivered := false
	for _, x := range subs {
		gone, err := s.send(ctx, &x.Subscription, payload)
		switch {
		case gone:
			if _, err := s.Pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id=$1`, x.id); err != nil {
				errs = append(errs, err)
			}
		case err != nil:
			errs = append(errs, err)
		default:
			delivered = true
		}
	}
	if delivered {
		return nil
	}
	if len(errs) == 0 {
		return ErrNoDevices // all subscriptions were gone
	}
	return errors.Join(errs...)
}

func (s *Service) send(ctx context.Context, sub *webpush.Subscription, payload []byte) (gone bool, err error) {
	opts := &webpush.Options{
		Subscriber:      strings.TrimPrefix(s.Subject, "mailto:"), // the library adds mailto: itself
		VAPIDPublicKey:  s.PublicKey,
		VAPIDPrivateKey: s.PrivateKey,
		TTL:             int((4 * time.Hour).Seconds()),
		Urgency:         webpush.UrgencyNormal,
	}
	if s.HTTP != nil {
		opts.HTTPClient = s.HTTP
	}
	resp, err := webpush.SendNotificationWithContext(ctx, payload, sub, opts)
	if err != nil {
		return false, fmt.Errorf("push to %s: %w", host(sub.Endpoint), err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return true, nil
	case resp.StatusCode >= 300:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return false, fmt.Errorf("push to %s: http %d: %s", host(sub.Endpoint), resp.StatusCode, body)
	}
	return false, nil
}

func host(endpoint string) string {
	if u, err := url.Parse(endpoint); err == nil {
		return u.Host
	}
	return "?"
}

// Handler exposes the public key and subscription management.
type Handler struct {
	Svc *Service
}

func (h *Handler) Register(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	mux.HandleFunc("GET /api/push/key", h.key)
	mux.Handle("POST /api/push/subscriptions", wrap(http.HandlerFunc(h.subscribe)))
	mux.Handle("DELETE /api/push/subscriptions", wrap(http.HandlerFunc(h.unsubscribe)))
	mux.Handle("POST /api/push/test", wrap(http.HandlerFunc(h.test)))
}

func (h *Handler) key(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]string{"public_key": h.Svc.PublicKey})
}

func (h *Handler) subscribe(w http.ResponseWriter, r *http.Request) {
	var in webpush.Subscription
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	u, err := url.Parse(in.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(in.Endpoint) > 2000 ||
		in.Keys.P256dh == "" || in.Keys.Auth == "" || len(in.Keys.P256dh) > 200 || len(in.Keys.Auth) > 100 {
		httpx.Error(w, http.StatusBadRequest, "Некорректная подписка на уведомления")
		return
	}
	// The endpoint identifies a browser; if another account signed in on it, it moves to this user.
	_, err = h.Svc.Pool.Exec(r.Context(), `
		INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth) VALUES ($1, $2, $3, $4)
		ON CONFLICT (endpoint) DO UPDATE SET user_id=EXCLUDED.user_id, p256dh=EXCLUDED.p256dh, auth=EXCLUDED.auth`,
		auth.UserID(r.Context()), in.Endpoint, in.Keys.P256dh, in.Keys.Auth)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) unsubscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := h.Svc.Pool.Exec(r.Context(), `DELETE FROM push_subscriptions WHERE user_id=$1 AND endpoint=$2`,
		auth.UserID(r.Context()), in.Endpoint); err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// test sends a sample notification so the user can check that reminders arrive.
func (h *Handler) test(w http.ResponseWriter, r *http.Request) {
	err := h.Svc.SendToUser(r.Context(), auth.UserID(r.Context()), Message{
		Title: "Английские карточки", Body: "Уведомления работают 👍", URL: "/cards", Tag: "test",
	})
	switch {
	case errors.Is(err, ErrNoDevices):
		httpx.Error(w, http.StatusConflict, "Уведомления не включены ни на одном устройстве")
	case err != nil:
		log.Printf("push test: %v", err)
		httpx.Error(w, http.StatusBadGateway, "Не удалось доставить уведомление. Попробуйте выключить и снова включить уведомления.")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
