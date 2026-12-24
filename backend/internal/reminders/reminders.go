// Package reminders sends study reminders at the times the user configured.
package reminders

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"englishcards/internal/push"
	"englishcards/internal/study"
)

type Scheduler struct {
	Pool  *pgxpool.Pool
	Study *study.Service
	Push  *push.Service
}

// FireWindow: a reminder may still be sent this long after its time
// (covers restarts and short downtime).
const FireWindow = 15

type slotCfg struct {
	Slot    int
	Minutes int
}

// pickSlot returns the slot that should fire at the given local minute of the day,
// or 0. If several slots are inside the window, the latest one wins.
func pickSlot(localMinutes int, slots []slotCfg) int {
	best, bestMin := 0, -1
	for _, s := range slots {
		if localMinutes >= s.Minutes && localMinutes < s.Minutes+FireWindow && s.Minutes > bestMin {
			best, bestMin = s.Slot, s.Minutes
		}
	}
	return best
}

var slotGreetings = map[int]string{
	1: "Доброе утро! ☀️",
	2: "Время обеда — самое время для пары слов 🍽",
	3: "Небольшой перерыв на английский? 📚",
	4: "Добрый вечер! 🌆",
	5: "Перед сном — короткое повторение 🌙",
}

func reminderMessage(slot int, sum study.Summary) push.Message {
	var lines []string
	if sum.DueNow > 0 {
		lines = append(lines, fmt.Sprintf("К повторению: %d %s.", sum.DueNow, plural(sum.DueNow, "слово", "слова", "слов")))
	}
	if sum.NewLeft > 0 {
		lines = append(lines, fmt.Sprintf("Новых на сегодня: %d.", sum.NewLeft))
	}
	return push.Message{
		Title: slotGreetings[slot],
		Body:  strings.Join(lines, "\n"),
		URL:   "/cards",
		Tag:   "reminder", // a new reminder replaces an unread one
	}
}

func plural(n int, one, few, many string) string {
	n %= 100
	if n >= 11 && n <= 14 {
		return many
	}
	switch n % 10 {
	case 1:
		return one
	case 2, 3, 4:
		return few
	}
	return many
}

// Run checks every minute which users should get a reminder.
func (b *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := b.sendDueReminders(ctx, time.Now()); err != nil {
			log.Printf("reminders: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type candidate struct {
	tz    *string
	slots []slotCfg
}

func (b *Scheduler) sendDueReminders(ctx context.Context, now time.Time) error {
	rows, err := b.Pool.Query(ctx, `
		SELECT u.id, u.timezone, s.slot, s.time_minutes
		FROM users u JOIN notification_slots s ON s.user_id = u.id
		WHERE u.notify_enabled AND s.enabled
		  AND EXISTS (SELECT 1 FROM push_subscriptions p WHERE p.user_id = u.id)`)
	if err != nil {
		return err
	}
	users := map[int64]*candidate{}
	for rows.Next() {
		var id int64
		var tz *string
		var s slotCfg
		if err := rows.Scan(&id, &tz, &s.Slot, &s.Minutes); err != nil {
			rows.Close()
			return err
		}
		c, ok := users[id]
		if !ok {
			c = &candidate{tz: tz}
			users[id] = c
		}
		c.slots = append(c.slots, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for userID, c := range users {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		local := now.In(study.LoadLocation(c.tz))
		slot := pickSlot(local.Hour()*60+local.Minute(), c.slots)
		if slot == 0 {
			continue
		}
		if err := b.remind(ctx, userID, slot, local, now); err != nil {
			log.Printf("reminders: user %d: %v", userID, err)
		}
	}
	return nil
}

func (b *Scheduler) remind(ctx context.Context, userID int64, slot int, local, now time.Time) error {
	localDate := local.Format("2006-01-02")
	var sent bool
	if err := b.Pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM notification_log WHERE user_id=$1 AND local_date=$2 AND slot=$3)`,
		userID, localDate, slot).Scan(&sent); err != nil || sent {
		return err
	}

	sum, err := b.Study.Summary(ctx, userID, now)
	if err != nil {
		return err
	}
	if sum.DueNow == 0 && sum.NewLeft == 0 {
		return nil // nothing to study — no reminder
	}

	// Claim the slot first so a reminder is never sent twice.
	tag, err := b.Pool.Exec(ctx,
		`INSERT INTO notification_log (user_id, local_date, slot) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		userID, localDate, slot)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}

	err = b.Push.SendToUser(ctx, userID, reminderMessage(slot, sum))
	switch {
	case err == nil, errors.Is(err, push.ErrNoDevices):
		return nil
	default:
		// Transient failure: release the claim so the next tick retries within the window.
		_, _ = b.Pool.Exec(ctx, `DELETE FROM notification_log WHERE user_id=$1 AND local_date=$2 AND slot=$3`,
			userID, localDate, slot)
		return err
	}
}
