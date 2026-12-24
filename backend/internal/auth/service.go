package auth

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	RefreshGrace    = 30 * time.Second // a just-rotated token still yields an access token (parallel tabs)
	cleanupInterval = time.Hour
)

// UserError is a message safe to show to the user.
type UserError struct {
	Status     int
	Message    string
	RetryAfter time.Duration
}

func (e *UserError) Error() string { return e.Message }

var (
	ErrSessionInvalid = errors.New("session is invalid")
)

// UserInit is called inside the transaction that creates a new user (default settings etc.).
type UserInit func(ctx context.Context, tx pgx.Tx, userID int64) error

type Service struct {
	Pool       *pgxpool.Pool
	Keys       Keys
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	InitUser   UserInit

	// Sign-in with the Telegram Login Widget; empty TelegramToken disables it.
	TelegramToken string
	telegramBot   atomic.Value // string: bot username for the widget, known after getMe
}

// SetTelegramBotName sets the bot username shown in the Login Widget (may be learned after startup).
func (s *Service) SetTelegramBotName(name string) { s.telegramBot.Store(name) }

// TelegramBotName returns the bot username, or "" while unknown (the web then hides the Telegram button).
func (s *Service) TelegramBotName() string {
	name, _ := s.telegramBot.Load().(string)
	return name
}

type Tokens struct {
	AccessToken  string
	AccessExpiry time.Time
	RefreshToken string // empty when the refresh token was not rotated
	UserID       int64
}

// createUser runs insertSQL (which must return the new id) and sets up default settings.
func (s *Service) createUser(ctx context.Context, tx pgx.Tx, insertSQL string, args ...any) (int64, error) {
	var userID int64
	if err := tx.QueryRow(ctx, insertSQL, args...).Scan(&userID); err != nil {
		return 0, err
	}
	if s.InitUser != nil {
		if err := s.InitUser(ctx, tx, userID); err != nil {
			return 0, err
		}
	}
	return userID, nil
}

// openSession creates a session for the user, commits tx and returns the tokens.
func (s *Service) openSession(ctx context.Context, tx pgx.Tx, userID int64, userAgent string, now time.Time) (Tokens, error) {
	refresh, refreshHash, err := NewRefreshToken()
	if err != nil {
		return Tokens{}, err
	}
	var sessionID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO sessions (user_id, refresh_hash, expires_at, user_agent, created_at, last_used_at)
		VALUES ($1, $2, $3, $4, $5, $5) RETURNING id::text`,
		userID, refreshHash, now.Add(s.RefreshTTL), truncate(userAgent, 300), now).Scan(&sessionID); err != nil {
		return Tokens{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Tokens{}, err
	}
	t, err := s.access(userID, sessionID, now)
	t.RefreshToken = refresh
	return t, err
}

// Refresh rotates the refresh token and issues a new access token.
//
// Presenting a token that was already rotated means it leaked (or a race between tabs):
// within RefreshGrace only an access token is issued, later the whole session is revoked.
func (s *Service) Refresh(ctx context.Context, token string, now time.Time) (Tokens, error) {
	if token == "" {
		return Tokens{}, ErrSessionInvalid
	}
	hash := HashRefresh(token)

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Tokens{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var sessionID string
	var userID int64
	var expiresAt time.Time
	err = tx.QueryRow(ctx,
		`SELECT id::text, user_id, expires_at FROM sessions WHERE refresh_hash=$1 FOR UPDATE`, hash,
	).Scan(&sessionID, &userID, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.refreshWithOldToken(ctx, tx, hash, now)
	}
	if err != nil {
		return Tokens{}, err
	}
	if !now.Before(expiresAt) {
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE id=$1`, sessionID); err != nil {
			return Tokens{}, err
		}
		return Tokens{}, errors.Join(ErrSessionInvalid, tx.Commit(ctx))
	}

	newToken, newHash, err := NewRefreshToken()
	if err != nil {
		return Tokens{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE sessions SET refresh_hash=$2, prev_hash=$3, rotated_at=$4, expires_at=$5, last_used_at=$4
		WHERE id=$1`, sessionID, newHash, hash, now, now.Add(s.RefreshTTL)); err != nil {
		return Tokens{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Tokens{}, err
	}
	t, err := s.access(userID, sessionID, now)
	t.RefreshToken = newToken
	return t, err
}

func (s *Service) refreshWithOldToken(ctx context.Context, tx pgx.Tx, hash []byte, now time.Time) (Tokens, error) {
	var sessionID string
	var userID int64
	var rotatedAt, expiresAt time.Time
	err := tx.QueryRow(ctx,
		`SELECT id::text, user_id, rotated_at, expires_at FROM sessions WHERE prev_hash=$1 FOR UPDATE`, hash,
	).Scan(&sessionID, &userID, &rotatedAt, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tokens{}, ErrSessionInvalid
	}
	if err != nil {
		return Tokens{}, err
	}
	if now.Sub(rotatedAt) <= RefreshGrace && now.Before(expiresAt) {
		return s.access(userID, sessionID, now)
	}
	log.Printf("auth: reuse of a rotated refresh token, revoking session %s of user %d", sessionID, userID)
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE id=$1`, sessionID); err != nil {
		return Tokens{}, err
	}
	return Tokens{}, errors.Join(ErrSessionInvalid, tx.Commit(ctx))
}

// Logout ends the session the refresh token belongs to.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	hash := HashRefresh(token)
	_, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE refresh_hash=$1 OR prev_hash=$1`, hash)
	return err
}

func (s *Service) access(userID int64, sessionID string, now time.Time) (Tokens, error) {
	tok, err := s.Keys.IssueAccess(userID, sessionID, now, s.AccessTTL)
	return Tokens{AccessToken: tok, AccessExpiry: now.Add(s.AccessTTL), UserID: userID}, err
}

// RunCleanup periodically removes expired sessions.
func (s *Service) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		now := time.Now()
		for _, q := range []struct {
			sql string
			arg time.Time
		}{
			{`DELETE FROM sessions WHERE expires_at < $1`, now},
		} {
			if _, err := s.Pool.Exec(ctx, q.sql, q.arg); err != nil && ctx.Err() == nil {
				log.Printf("auth cleanup: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func ceilSeconds(d time.Duration) int {
	return int((d + time.Second - 1) / time.Second)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}
