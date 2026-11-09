package profile

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"englishcards/internal/auth"
	"englishcards/internal/httpx"
	"englishcards/internal/study"
)

// Default reminder times: утро, обед, середина дня, вечер, перед сном.
var DefaultSlots = []int{9 * 60, 13 * 60, 15*60 + 30, 18 * 60, 21 * 60}

const (
	MinSlotMinutes = 9 * 60
	MaxSlotMinutes = 21 * 60
)

type Store struct {
	Pool *pgxpool.Pool
}

// Upsert creates the user on first visit and refreshes the Telegram profile fields.
func (s *Store) Upsert(ctx context.Context, u auth.TGUser) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var inserted bool
	err = tx.QueryRow(ctx, `
		INSERT INTO users (id, first_name, last_name, username, can_message)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id) DO UPDATE SET
			first_name = EXCLUDED.first_name,
			last_name = EXCLUDED.last_name,
			username = EXCLUDED.username,
			can_message = users.can_message OR EXCLUDED.can_message,
			updated_at = now()
		WHERE (users.first_name, users.last_name, users.username) IS DISTINCT FROM
		      (EXCLUDED.first_name, EXCLUDED.last_name, EXCLUDED.username)
		   OR (EXCLUDED.can_message AND NOT users.can_message)
		RETURNING (xmax = 0)`,
		u.ID, u.FirstName, u.LastName, u.Username, u.AllowsWriteToPM,
	).Scan(&inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // nothing changed
	}
	if err != nil {
		return err
	}
	if inserted {
		for i, m := range DefaultSlots {
			if _, err := tx.Exec(ctx,
				`INSERT INTO notification_slots (user_id, slot, time_minutes) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
				u.ID, i+1, m); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

type Slot struct {
	Slot    int    `json:"slot"`
	Time    string `json:"time"` // "HH:MM"
	Enabled bool   `json:"enabled"`
}

type Me struct {
	User struct {
		ID        int64  `json:"id"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Username  string `json:"username"`
	} `json:"user"`
	Settings struct {
		DailyNewLimit int    `json:"daily_new_limit"`
		NotifyEnabled bool   `json:"notify_enabled"`
		Timezone      string `json:"timezone"`
		CanMessage    bool   `json:"can_message"`
	} `json:"settings"`
	Notifications []Slot `json:"notifications"`
	Stats         struct {
		Total    int `json:"total"`
		Learned  int `json:"learned"`
		ToLearn  int `json:"to_learn"`
		Excluded int `json:"excluded"`
		DueNow   int `json:"due_now"`
		NewLeft  int `json:"new_left"`
	} `json:"stats"`
}

type Handler struct {
	Store *Store
	Study *study.Service
}

func (h *Handler) Register(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	mux.Handle("GET /api/me", wrap(http.HandlerFunc(h.me)))
	mux.Handle("PATCH /api/me/settings", wrap(http.HandlerFunc(h.updateSettings)))
	mux.Handle("PUT /api/me/notifications", wrap(http.HandlerFunc(h.updateNotifications)))
}

func (h *Handler) load(ctx context.Context, userID int64) (Me, error) {
	var me Me
	var tz *string
	err := h.Store.Pool.QueryRow(ctx, `
		SELECT id, first_name, last_name, username, daily_new_limit, notify_enabled, timezone, can_message
		FROM users WHERE id=$1`, userID,
	).Scan(&me.User.ID, &me.User.FirstName, &me.User.LastName, &me.User.Username,
		&me.Settings.DailyNewLimit, &me.Settings.NotifyEnabled, &tz, &me.Settings.CanMessage)
	if err != nil {
		return me, err
	}
	me.Settings.Timezone = study.LoadLocation(tz).String()

	rows, err := h.Store.Pool.Query(ctx,
		`SELECT slot, time_minutes, enabled FROM notification_slots WHERE user_id=$1 ORDER BY slot`, userID)
	if err != nil {
		return me, err
	}
	defer rows.Close()
	me.Notifications = []Slot{}
	for rows.Next() {
		var s Slot
		var minutes int
		if err := rows.Scan(&s.Slot, &minutes, &s.Enabled); err != nil {
			return me, err
		}
		s.Time = fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
		me.Notifications = append(me.Notifications, s)
	}
	if err := rows.Err(); err != nil {
		return me, err
	}

	err = h.Store.Pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE learned_at IS NOT NULL),
		       count(*) FILTER (WHERE included AND learned_at IS NULL),
		       count(*) FILTER (WHERE NOT included)
		FROM words WHERE user_id=$1`, userID,
	).Scan(&me.Stats.Total, &me.Stats.Learned, &me.Stats.ToLearn, &me.Stats.Excluded)
	if err != nil {
		return me, err
	}
	sum, err := h.Study.Summary(ctx, userID, time.Now())
	if err != nil {
		return me, err
	}
	me.Stats.DueNow, me.Stats.NewLeft = sum.DueNow, sum.NewLeft
	return me, nil
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
	// The client reports its timezone; it is stored only until the user picks one.
	if tz := r.Header.Get("X-Timezone"); tz != "" && validTimezone(tz) {
		if _, err := h.Store.Pool.Exec(r.Context(),
			`UPDATE users SET timezone=$2 WHERE id=$1 AND timezone IS NULL`, userID, tz); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	h.respond(w, r, userID)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, userID int64) {
	me, err := h.load(r.Context(), userID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, me)
}

func (h *Handler) updateSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DailyNewLimit *int    `json:"daily_new_limit"`
		NotifyEnabled *bool   `json:"notify_enabled"`
		Timezone      *string `json:"timezone"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.DailyNewLimit != nil && (*in.DailyNewLimit < 1 || *in.DailyNewLimit > 100) {
		httpx.Error(w, http.StatusBadRequest, "Количество новых слов в день — от 1 до 100")
		return
	}
	if in.Timezone != nil && !validTimezone(*in.Timezone) {
		httpx.Error(w, http.StatusBadRequest, "Неизвестный часовой пояс")
		return
	}
	userID := auth.UserID(r.Context())
	_, err := h.Store.Pool.Exec(r.Context(), `
		UPDATE users SET
			daily_new_limit = COALESCE($2, daily_new_limit),
			notify_enabled  = COALESCE($3, notify_enabled),
			timezone        = COALESCE($4, timezone),
			updated_at = now()
		WHERE id = $1`, userID, in.DailyNewLimit, in.NotifyEnabled, in.Timezone)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	h.respond(w, r, userID)
}

func (h *Handler) updateNotifications(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Slots []Slot `json:"slots"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.Slots) != len(DefaultSlots) {
		httpx.Error(w, http.StatusBadRequest, "Ожидается 5 напоминаний")
		return
	}
	seen := map[int]bool{}
	minutes := make([]int, len(in.Slots))
	for i, s := range in.Slots {
		m, err := ParseClock(s.Time)
		if s.Slot < 1 || s.Slot > len(DefaultSlots) || seen[s.Slot] || err != nil {
			httpx.Error(w, http.StatusBadRequest, "Некорректное время напоминания")
			return
		}
		if m < MinSlotMinutes || m > MaxSlotMinutes {
			httpx.Error(w, http.StatusBadRequest, "Время напоминаний — с 09:00 до 21:00")
			return
		}
		seen[s.Slot] = true
		minutes[i] = m
	}

	userID := auth.UserID(r.Context())
	tx, err := h.Store.Pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck
	for i, s := range in.Slots {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO notification_slots (user_id, slot, time_minutes, enabled) VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id, slot) DO UPDATE SET time_minutes=EXCLUDED.time_minutes, enabled=EXCLUDED.enabled`,
			userID, s.Slot, minutes[i], s.Enabled); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, err)
		return
	}
	h.respond(w, r, userID)
}

// ParseClock parses "HH:MM" into minutes since midnight.
func ParseClock(s string) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, err
	}
	return t.Hour()*60 + t.Minute(), nil
}

func validTimezone(name string) bool {
	if name == "" || name == "Local" {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}
