package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/argon2"

	"englishcards/internal/httpx"
)

// Sign-in with a login (or e-mail) and password.

const (
	MinPasswordLen   = 8
	MaxPasswordLen   = 128
	MaxFailedLogins  = 5                // wrong passwords in a row before a temporary lock
	LoginLockTimeout = 15 * time.Minute // lock duration
)

// Argon2id parameters (OWASP recommendation: m=19 MiB, t=2, p=1).
const (
	argonTime    = 2
	argonMemory  = 19 * 1024
	argonThreads = 1
	argonKeyLen  = 32
	argonSaltLen = 16
)

// HashPassword returns a self-describing argon2id hash in the PHC string format.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// CheckPassword compares the password with a hash made by HashPassword (with any parameters).
func CheckPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	key, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(key) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(key)))
	return subtle.ConstantTimeCompare(got, key) == 1
}

// dummyHash is checked when the login does not exist, so the response time does not reveal it.
var dummyHash, _ = HashPassword("not-a-real-password")

var loginRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{2,31}$`)

type RegisterInput struct {
	Name     string `json:"name"` // optional; the login is used when empty
	Login    string `json:"login"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func validateRegistration(in *RegisterInput) error {
	bad := func(msg string) error { return &UserError{Status: 400, Message: msg} }
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.Login = strings.TrimSpace(in.Login)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if utf8.RuneCountInString(in.Name) > 60 {
		return bad("Имя — не длиннее 60 символов")
	}
	if in.Name == "" {
		in.Name = in.Login
	}
	if !loginRe.MatchString(in.Login) {
		return bad("Логин — от 3 до 32 символов: латинские буквы, цифры, «_», «.» или «-», начинается с буквы")
	}
	if addr, err := mail.ParseAddress(in.Email); err != nil || addr.Address != in.Email ||
		len(in.Email) > 254 || !strings.Contains(in.Email[strings.LastIndexByte(in.Email, '@')+1:], ".") {
		return bad("Введите корректный email, например name@example.com")
	}
	if n := utf8.RuneCountInString(in.Password); n < MinPasswordLen || n > MaxPasswordLen {
		return bad(fmt.Sprintf("Пароль — от %d до %d символов", MinPasswordLen, MaxPasswordLen))
	}
	if strings.EqualFold(in.Password, in.Login) || strings.EqualFold(in.Password, in.Email) {
		return bad("Пароль не должен совпадать с логином или email")
	}
	return nil
}

// Register creates an account with a login, e-mail and password and opens a session.
func (s *Service) Register(ctx context.Context, in RegisterInput, userAgent string, now time.Time) (Tokens, error) {
	if err := validateRegistration(&in); err != nil {
		return Tokens{}, err
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return Tokens{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Tokens{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var loginTaken, emailTaken bool
	if err := tx.QueryRow(ctx, `SELECT
			EXISTS(SELECT 1 FROM users WHERE lower(login) = lower($1)),
			EXISTS(SELECT 1 FROM users WHERE lower(email) = $2)`, in.Login, in.Email,
	).Scan(&loginTaken, &emailTaken); err != nil {
		return Tokens{}, err
	}
	switch {
	case loginTaken:
		return Tokens{}, &UserError{Status: 409, Message: "Этот логин уже занят"}
	case emailTaken:
		return Tokens{}, &UserError{Status: 409, Message: "Аккаунт с этим email уже есть. Войдите в него."}
	}

	userID, err := s.createUser(ctx, tx,
		`INSERT INTO users (login, email, password_hash, name) VALUES ($1, $2, $3, $4) RETURNING id`,
		in.Login, in.Email, hash, in.Name)
	if isUniqueViolation(err) { // a parallel registration won the race
		return Tokens{}, &UserError{Status: 409, Message: "Этот логин или email уже заняты"}
	}
	if err != nil {
		return Tokens{}, err
	}
	return s.openSession(ctx, tx, userID, userAgent, now)
}

var errBadCredentials = &UserError{Status: 401, Message: "Неверный логин или пароль"}

// Login checks the password for a login or e-mail and opens a session.
// After MaxFailedLogins wrong passwords in a row the account is locked for LoginLockTimeout.
func (s *Service) Login(ctx context.Context, identifier, password, userAgent string, now time.Time) (Tokens, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" || password == "" || len(password) > 4*MaxPasswordLen {
		return Tokens{}, errBadCredentials
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Tokens{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var userID int64
	var hash string
	var failed int
	var lockedUntil *time.Time
	err = tx.QueryRow(ctx, `
		SELECT id, password_hash, failed_logins, locked_until FROM users
		WHERE password_hash IS NOT NULL AND (lower(login) = lower($1) OR lower(email) = lower($1))
		FOR UPDATE`, identifier,
	).Scan(&userID, &hash, &failed, &lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		CheckPassword(password, dummyHash)
		return Tokens{}, errBadCredentials
	}
	if err != nil {
		return Tokens{}, err
	}
	if lockedUntil != nil && now.Before(*lockedUntil) {
		wait := lockedUntil.Sub(now)
		return Tokens{}, &UserError{Status: 429, RetryAfter: wait,
			Message: fmt.Sprintf("Слишком много неверных попыток. Попробуйте через %d мин.", (ceilSeconds(wait)+59)/60)}
	}

	if !CheckPassword(password, hash) {
		failed++
		var lock *time.Time
		if failed >= MaxFailedLogins {
			t := now.Add(LoginLockTimeout)
			lock, failed = &t, 0
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET failed_logins=$2, locked_until=$3 WHERE id=$1`, userID, failed, lock); err != nil {
			return Tokens{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Tokens{}, err
		}
		return Tokens{}, errBadCredentials
	}

	if _, err := tx.Exec(ctx, `UPDATE users SET failed_logins=0, locked_until=NULL WHERE id=$1`, userID); err != nil {
		return Tokens{}, err
	}
	return s.openSession(ctx, tx, userID, userAgent, now)
}

func isUniqueViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == "23505"
}

// --- HTTP

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in RegisterInput
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := h.Svc.Register(r.Context(), in, r.UserAgent(), time.Now())
	if err != nil {
		writeErr(w, err)
		return
	}
	h.writeTokens(w, t, true)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Login    string `json:"login"` // login or e-mail
		Password string `json:"password"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := h.Svc.Login(r.Context(), in.Login, in.Password, r.UserAgent(), time.Now())
	if err != nil {
		writeErr(w, err)
		return
	}
	h.writeTokens(w, t, false)
}
