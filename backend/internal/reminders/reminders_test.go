package reminders

import (
	"strings"
	"testing"
	"time"

	"englishcards/internal/study"
)

func TestPickSlot(t *testing.T) {
	slots := []slotCfg{{1, 540}, {2, 780}, {3, 930}, {4, 1080}, {5, 1260}}
	cases := []struct {
		minute int
		want   int
	}{
		{539, 0},  // 08:59
		{540, 1},  // 09:00
		{554, 1},  // 09:14
		{555, 0},  // 09:15 — outside window
		{935, 3},  // 15:35
		{1260, 5}, // 21:00
		{1300, 0},
	}
	for _, c := range cases {
		if got := pickSlot(c.minute, slots); got != c.want {
			t.Errorf("minute %d: got slot %d, want %d", c.minute, got, c.want)
		}
	}
	// Overlapping slots: latest wins.
	if got := pickSlot(545, []slotCfg{{1, 540}, {2, 545}}); got != 2 {
		t.Errorf("overlap: got %d, want 2", got)
	}
}

func TestSlotUsesUserTimezone(t *testing.T) {
	// 06:00 UTC == 09:00 in Moscow (UTC+3) → morning slot for a Moscow user.
	now := time.Date(2026, 5, 1, 6, 0, 0, 0, time.UTC)
	tz := "Europe/Moscow"
	local := now.In(study.LoadLocation(&tz))
	if got := pickSlot(local.Hour()*60+local.Minute(), []slotCfg{{1, 540}}); got != 1 {
		t.Fatalf("expected morning slot, got %d", got)
	}
	tz = "Asia/Novosibirsk" // UTC+7 → 13:00, no morning slot
	local = now.In(study.LoadLocation(&tz))
	if got := pickSlot(local.Hour()*60+local.Minute(), []slotCfg{{1, 540}}); got != 0 {
		t.Fatalf("expected no slot, got %d", got)
	}
}

func TestReminderText(t *testing.T) {
	msg := reminderMessage(1, study.Summary{DueNow: 3, NewLeft: 5})
	text := msg.Body
	if msg.Title == "" || !strings.Contains(text, "3 слова") || !strings.Contains(text, "Новых на сегодня: 5") {
		t.Fatalf("unexpected text: %q", text)
	}
	for n, want := range map[int]string{1: "слово", 2: "слова", 5: "слов", 11: "слов", 21: "слово", 112: "слов"} {
		if got := plural(n, "слово", "слова", "слов"); got != want {
			t.Errorf("plural(%d) = %s, want %s", n, got, want)
		}
	}
}
