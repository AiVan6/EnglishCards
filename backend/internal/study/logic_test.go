package study

import (
	"testing"
	"time"
)

func TestApplyAnswer_KnownHidesFor6h(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	p := ApplyAnswer(Progress{}, true, now)
	if p.IntroducedAt == nil || !p.IntroducedAt.Equal(now) {
		t.Fatal("word must be introduced on first answer")
	}
	if !p.DueAt.Equal(now.Add(6 * time.Hour)) {
		t.Fatalf("due = %v, want +6h", p.DueAt)
	}
	if p.Streak != 1 {
		t.Fatalf("streak = %d, want 1", p.Streak)
	}
}

func TestApplyAnswer_UnknownReturnsSoon(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	p := ApplyAnswer(Progress{Streak: 2, LastCorrectAt: ptr(now.Add(-7 * time.Hour))}, false, now)
	if p.Streak != 0 {
		t.Fatalf("streak must reset, got %d", p.Streak)
	}
	if !p.DueAt.Equal(now.Add(RelearnDelay)) {
		t.Fatalf("due = %v, want +%v", p.DueAt, RelearnDelay)
	}
}

func TestApplyAnswer_LearnedAfterThreeSpacedAnswers(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	p := ApplyAnswer(Progress{}, true, t0)
	p = ApplyAnswer(p, true, t0.Add(6*time.Hour))
	if p.LearnedAt != nil {
		t.Fatal("must not be learned after 2 answers")
	}
	p = ApplyAnswer(p, true, t0.Add(12*time.Hour))
	if p.LearnedAt == nil || p.Streak != 3 {
		t.Fatalf("must be learned after 3 spaced answers, streak=%d", p.Streak)
	}

	// "Не знаю" un-learns the word.
	p = ApplyAnswer(p, false, t0.Add(20*time.Hour))
	if p.LearnedAt != nil || p.Streak != 0 {
		t.Fatal("wrong answer must reset learned state")
	}
}

func TestApplyAnswer_QuickRepeatsDoNotCount(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	p := ApplyAnswer(Progress{}, true, t0)
	p = ApplyAnswer(p, true, t0.Add(time.Hour))
	p = ApplyAnswer(p, true, t0.Add(2*time.Hour))
	if p.Streak != 1 || p.LearnedAt != nil {
		t.Fatalf("answers closer than 6h must not increase streak, got %d", p.Streak)
	}
}

func TestStartOfLocalDay(t *testing.T) {
	tz := "Asia/Vladivostok" // UTC+10
	loc := LoadLocation(&tz)
	now := time.Date(2026, 3, 1, 15, 30, 0, 0, time.UTC) // 01:30 on Mar 2 local
	got := StartOfLocalDay(now, loc)
	want := time.Date(2026, 3, 2, 0, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestLoadLocationFallback(t *testing.T) {
	bad := "Mars/Olympus"
	if LoadLocation(&bad).String() != DefaultTimezone {
		t.Fatal("unknown timezone must fall back to default")
	}
	if LoadLocation(nil).String() != DefaultTimezone {
		t.Fatal("nil timezone must fall back to default")
	}
}
