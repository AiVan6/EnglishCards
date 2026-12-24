package profile

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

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

// InitUser creates default reminder slots for a newly registered user.
func InitUser(ctx context.Context, tx pgx.Tx, userID int64) error {
	for i, m := range DefaultSlots {
		if _, err := tx.Exec(ctx,
			`INSERT INTO notification_slots (user_id, slot, time_minutes) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			userID, i+1, m); err != nil {
			return err
		}
	}
	return nil
}

type Slot struct {
	Slot    int    `json:"slot"`
	Time    string `json:"time"` // "HH:MM"
	Enabled bool   `json:"enabled"`
}

type Me struct {
	User struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Login string `json:"login"` // empty for Telegram accounts
		Email string `json:"email"`
		// Telegram account (signs in with Telegram); the username may be empty.
		Telegram         bool   `json:"telegram"`
		TelegramUsername string `json:"telegram_username"`
	} `json:"user"`
	Settings struct {
		DailyNewLimit int    `json:"daily_new_limit"`
		NotifyEnabled bool   `json:"notify_enabled"`
		Timezone      string `json:"timezone"`
		PushDevices   int    `json:"push_devices"` // devices subscribed to reminders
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
	Pool  *pgxpool.Pool
	Study *study.Service
}

func (h *Handler) Register(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	mux.Handle("GET /api/me", wrap(http.HandlerFunc(h.me)))
	mux.Handle("PATCH /api/me/settings", wrap(http.HandlerFunc(h.updateSettings)))
	mux.Handle("PUT /api/me/notifications", wrap(http.HandlerFunc(h.updateNotifications)))
}

func (h *Handler) load(ctx context.Context, userID int64) (Me, error) {
	var me Me
	var tz, login, email *string
	err := h.Pool.QueryRow(ctx, `
		SELECT id, name, login, email, telegram_id IS NOT NULL, telegram_username, daily_new_limit, notify_enabled, timezone,
		       (SELECT count(*) FROM push_subscriptions p WHERE p.user_id = users.id)
		FROM users WHERE id=$1`, userID,
	).Scan(&me.User.ID, &me.User.Name, &login, &email, &me.User.Telegram, &me.User.TelegramUsername,
		&me.Settings.DailyNewLimit, &me.Settings.NotifyEnabled, &tz, &me.Settings.PushDevices)
	if err != nil {
		return me, err
	}
	me.Settings.Timezone = study.LoadLocation(tz).String()
	if login != nil {
		me.User.Login = *login
	}
	if email != nil {
		me.User.Email = *email
	}

	rows, err := h.Pool.Query(ctx,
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

	err = h.Pool.QueryRow(ctx, `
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
		if _, err := h.Pool.Exec(r.Context(),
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
		Name          *string `json:"name"`
		DailyNewLimit *int    `json:"daily_new_limit"`
		NotifyEnabled *bool   `json:"notify_enabled"`
		Timezone      *string `json:"timezone"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Name != nil {
		name := strings.Join(strings.Fields(*in.Name), " ")
		if name == "" || utf8.RuneCountInString(name) > 60 {
			httpx.Error(w, http.StatusBadRequest, "Имя — от 1 до 60 символов")
			return
		}
		in.Name = &name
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
	_, err := h.Pool.Exec(r.Context(), `
		UPDATE users SET
			daily_new_limit = COALESCE($2, daily_new_limit),
			notify_enabled  = COALESCE($3, notify_enabled),
			timezone        = COALESCE($4, timezone),
			name            = COALESCE($5, name),
			updated_at = now()
		WHERE id = $1`, userID, in.DailyNewLimit, in.NotifyEnabled, in.Timezone, in.Name)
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
	tx, err := h.Pool.Begin(r.Context())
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
