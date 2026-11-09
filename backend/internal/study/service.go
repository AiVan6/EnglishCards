package study

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrWordNotFound = errors.New("word not found")

type Card struct {
	ID            int64  `json:"id"`
	English       string `json:"english"`
	Translation   string `json:"translation"`
	Transcription string `json:"transcription"`
	IsNew         bool   `json:"is_new"`
}

type Summary struct {
	DueNow    int        `json:"due_now"`   // reviews available right now
	NewLeft   int        `json:"new_left"`  // new words still available today
	NewTotal  int        `json:"new_total"` // new (never studied) included words
	Included  int        `json:"included"`  // words participating in study
	NextDueAt *time.Time `json:"next_due_at"`
}

type Next struct {
	Card    *Card   `json:"card"`
	Summary Summary `json:"summary"`
}

type Service struct {
	Pool *pgxpool.Pool
}

// userParams loads the settings that affect the queue.
func (s *Service) userParams(ctx context.Context, userID int64) (*time.Location, int, error) {
	var tz *string
	var limit int
	err := s.Pool.QueryRow(ctx, `SELECT timezone, daily_new_limit FROM users WHERE id=$1`, userID).Scan(&tz, &limit)
	if err != nil {
		return nil, 0, err
	}
	return LoadLocation(tz), limit, nil
}

// Summary returns queue counters for the user.
func (s *Service) Summary(ctx context.Context, userID int64, now time.Time) (Summary, error) {
	loc, limit, err := s.userParams(ctx, userID)
	if err != nil {
		return Summary{}, err
	}
	return s.summary(ctx, userID, now, loc, limit)
}

func (s *Service) summary(ctx context.Context, userID int64, now time.Time, loc *time.Location, limit int) (Summary, error) {
	var sum Summary
	var introducedToday int
	err := s.Pool.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE included),
			count(*) FILTER (WHERE included AND introduced_at IS NOT NULL AND due_at <= $2),
			count(*) FILTER (WHERE included AND introduced_at IS NULL),
			count(*) FILTER (WHERE introduced_at >= $3),
			min(due_at) FILTER (WHERE included AND introduced_at IS NOT NULL AND due_at > $2)
		FROM words WHERE user_id = $1`,
		userID, now, StartOfLocalDay(now, loc),
	).Scan(&sum.Included, &sum.DueNow, &sum.NewTotal, &introducedToday, &sum.NextDueAt)
	if err != nil {
		return sum, err
	}
	sum.NewLeft = max(0, min(sum.NewTotal, limit-introducedToday))
	return sum, nil
}

const cardCols = `id, english, translation, transcription, introduced_at IS NULL`

// Next picks the next card. excludeID is the card that was just answered, so it is
// not shown twice in a row unless it is the only one left.
func (s *Service) Next(ctx context.Context, userID, excludeID int64, now time.Time) (Next, error) {
	loc, limit, err := s.userParams(ctx, userID)
	if err != nil {
		return Next{}, err
	}
	sum, err := s.summary(ctx, userID, now, loc, limit)
	if err != nil {
		return Next{}, err
	}
	res := Next{Summary: sum}

	queries := []struct {
		enabled bool
		sql     string
		args    []any
	}{
		// 1. Words due for review (oldest first).
		{true, `SELECT ` + cardCols + ` FROM words
			WHERE user_id=$1 AND included AND introduced_at IS NOT NULL AND due_at <= $2 AND id <> $3
			ORDER BY due_at, id LIMIT 1`, []any{userID, now, excludeID}},
		// 2. New words, within today's quota (in the order they were added).
		{sum.NewLeft > 0, `SELECT ` + cardCols + ` FROM words
			WHERE user_id=$1 AND included AND introduced_at IS NULL
			ORDER BY created_at, id LIMIT 1`, []any{userID}},
		// 3. Words from "Не знаю" that are due in a moment — better than an empty screen.
		{true, `SELECT ` + cardCols + ` FROM words
			WHERE user_id=$1 AND included AND introduced_at IS NOT NULL AND due_at <= $2
			ORDER BY (id = $3), due_at, id LIMIT 1`, []any{userID, now.Add(RelearnWindow), excludeID}},
	}

	for _, q := range queries {
		if !q.enabled {
			continue
		}
		var c Card
		err := s.Pool.QueryRow(ctx, q.sql, q.args...).Scan(&c.ID, &c.English, &c.Translation, &c.Transcription, &c.IsNew)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return res, err
		}
		res.Card = &c
		return res, nil
	}
	return res, nil
}

type AnswerInput struct {
	WordID   int64  `json:"word_id"`
	Mode     string `json:"mode"`
	Known    bool   `json:"known"`
	AnswerID string `json:"answer_id"`
}

// Answer stores the answer and updates the word schedule atomically.
// A repeated AnswerID (double tap, network retry) is ignored.
func (s *Service) Answer(ctx context.Context, userID int64, in AnswerInput, now time.Time) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var p Progress
	err = tx.QueryRow(ctx, `
		SELECT introduced_at, due_at, correct_streak, last_correct_at, learned_at
		FROM words WHERE id=$1 AND user_id=$2 FOR UPDATE`, in.WordID, userID,
	).Scan(&p.IntroducedAt, &p.DueAt, &p.Streak, &p.LastCorrectAt, &p.LearnedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrWordNotFound
	}
	if err != nil {
		return err
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO reviews (user_id, answer_id, word_id, mode, known)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, answer_id) DO NOTHING`,
		userID, in.AnswerID, in.WordID, in.Mode, in.Known)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil // duplicate submit: already applied
	}

	p = ApplyAnswer(p, in.Known, now)
	_, err = tx.Exec(ctx, `
		UPDATE words SET introduced_at=$3, due_at=$4, correct_streak=$5, last_correct_at=$6, learned_at=$7, updated_at=now()
		WHERE id=$1 AND user_id=$2`,
		in.WordID, userID, p.IntroducedAt, p.DueAt, p.Streak, p.LastCorrectAt, p.LearnedAt)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
