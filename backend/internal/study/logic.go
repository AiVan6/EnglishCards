package study

import (
	"time"
	_ "time/tzdata" // timezone database is embedded so the binary works in minimal containers
)

const (
	// ReviewInterval: after "Знаю"/"Запомнил" the word is hidden for this long.
	ReviewInterval = 6 * time.Hour
	// RelearnDelay: after "Не знаю" the word comes back almost immediately,
	// behind other due cards.
	RelearnDelay = time.Minute
	// RelearnWindow: when nothing else is due, words due within this window
	// are shown right away instead of an empty screen.
	RelearnWindow = 5 * time.Minute
	// LearnedStreak: word is "learned" after this many correct answers in a row,
	// each at least ReviewInterval apart.
	LearnedStreak = 3
	// DefaultTimezone is used until the client reports the real one.
	DefaultTimezone = "Europe/Moscow"
)

// Progress is the per-word learning state (shared between both study modes).
type Progress struct {
	IntroducedAt  *time.Time
	DueAt         *time.Time
	Streak        int
	LastCorrectAt *time.Time
	LearnedAt     *time.Time
}

// ApplyAnswer returns the new progress after an answer.
func ApplyAnswer(p Progress, known bool, now time.Time) Progress {
	if p.IntroducedAt == nil {
		p.IntroducedAt = ptr(now)
	}
	if !known {
		p.Streak = 0
		p.LearnedAt = nil
		p.DueAt = ptr(now.Add(RelearnDelay))
		return p
	}

	// Count the answer towards "learned" only if enough time passed since the last
	// correct one (a small tolerance covers clock jitter around the 6h boundary).
	if p.LastCorrectAt == nil || now.Sub(*p.LastCorrectAt) >= ReviewInterval-time.Minute {
		p.Streak++
		p.LastCorrectAt = ptr(now)
	}
	if p.Streak >= LearnedStreak && p.LearnedAt == nil {
		p.LearnedAt = ptr(now)
	}
	p.DueAt = ptr(now.Add(ReviewInterval))
	return p
}

// LoadLocation resolves a stored timezone name, falling back to the default.
func LoadLocation(name *string) *time.Location {
	if name != nil && *name != "" {
		if loc, err := time.LoadLocation(*name); err == nil {
			return loc
		}
	}
	loc, err := time.LoadLocation(DefaultTimezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// StartOfLocalDay returns midnight of the user's current local day.
func StartOfLocalDay(now time.Time, loc *time.Location) time.Time {
	l := now.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, loc)
}

func ptr[T any](v T) *T { return &v }
