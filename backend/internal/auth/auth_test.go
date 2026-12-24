package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestAccessToken(t *testing.T) {
	keys := NewKeys("secret-1")
	now := time.Unix(1_800_000_000, 0)
	tok, err := keys.IssueAccess(42, "sid", now, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	if id, err := keys.ParseAccess(tok, now.Add(time.Minute)); err != nil || id != 42 {
		t.Fatalf("valid token: id=%d err=%v", id, err)
	}
	if _, err := keys.ParseAccess(tok, now.Add(16*time.Minute)); err == nil {
		t.Fatal("expired token accepted")
	}
	if _, err := NewKeys("secret-2").ParseAccess(tok, now); err == nil {
		t.Fatal("token signed with another secret accepted")
	}

	// alg=none with the same claims must be rejected.
	parts := strings.Split(tok, ".")
	none := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	if _, err := keys.ParseAccess(none+"."+parts[1]+".", now); err == nil {
		t.Fatal("alg=none accepted")
	}
	// Tampered payload.
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	forged := base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(payload), `"sub":"42"`, `"sub":"1"`, 1)))
	if _, err := keys.ParseAccess(parts[0]+"."+forged+"."+parts[2], now); err == nil {
		t.Fatal("tampered token accepted")
	}
}

func TestRefreshTokens(t *testing.T) {
	a, ha, err := NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := NewRefreshToken()
	if a == b || len(a) < 40 {
		t.Fatalf("weak refresh tokens: %q %q", a, b)
	}
	if string(HashRefresh(a)) != string(ha) {
		t.Fatal("hash mismatch")
	}
}

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil || !strings.HasPrefix(h, "$argon2id$") {
		t.Fatalf("hash %q, %v", h, err)
	}
	h2, _ := HashPassword("correct horse")
	if h == h2 {
		t.Fatal("hashes must be salted")
	}
	if !CheckPassword("correct horse", h) {
		t.Fatal("right password rejected")
	}
	for _, bad := range []string{"correct hors", "Correct horse", ""} {
		if CheckPassword(bad, h) {
			t.Fatalf("wrong password %q accepted", bad)
		}
	}
	for _, broken := range []string{"", "plain", "$argon2i$v=19$m=1,t=1,p=1$c2FsdA$a2V5", h[:len(h)-10]} {
		if CheckPassword("correct horse", broken) {
			t.Fatalf("malformed hash %q accepted", broken)
		}
	}
}

func TestValidateRegistration(t *testing.T) {
	ok := RegisterInput{Login: " Anna_01 ", Email: " Anna@Example.COM ", Password: "s3cret-pass"}
	if err := validateRegistration(&ok); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	named := RegisterInput{Name: "  Анна   Петрова ", Login: "anna", Email: "a@b.ru", Password: "12345678"}
	if err := validateRegistration(&named); err != nil || named.Name != "Анна Петрова" {
		t.Fatalf("name not normalized: %q %v", named.Name, err)
	}
	if ok.Login != "Anna_01" || ok.Email != "anna@example.com" || ok.Name != "Anna_01" {
		t.Fatalf("not normalized: %+v", ok)
	}
	bad := []RegisterInput{
		{Login: "an", Email: "a@b.ru", Password: "12345678"},                                  // login too short
		{Login: "1anna", Email: "a@b.ru", Password: "12345678"},                               // starts with a digit
		{Login: "анна", Email: "a@b.ru", Password: "12345678"},                                // not latin
		{Login: "anna@x", Email: "a@b.ru", Password: "12345678"},                              // looks like an e-mail
		{Login: "anna", Email: "not-an-email", Password: "12345678"},                          // bad e-mail
		{Login: "anna", Email: "Anna <a@b.ru>", Password: "12345678"},                         // display name
		{Login: "anna", Email: "a@localhost", Password: "12345678"},                           // no domain dot
		{Login: "anna", Email: "a@b.ru", Password: "1234567"},                                 // short password
		{Login: "annabelle", Email: "a@b.ru", Password: "ANNABELLE"},                          // password = login
		{Login: "anna", Email: "a@b.ru", Password: strings.Repeat("x", 129)},                  // long password
		{Name: strings.Repeat("я", 61), Login: "anna", Email: "a@b.ru", Password: "12345678"}, // long name
	}
	for _, in := range bad {
		if err := validateRegistration(&in); err == nil {
			t.Errorf("accepted %+v", in)
		}
	}
}

// signWidget builds Login Widget data the way Telegram does.
func signWidget(fields map[string]string, token string) map[string]string {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, k+"="+fields[k])
	}
	secret := sha256.Sum256([]byte(token))
	out := map[string]string{"hash": hex.EncodeToString(hmacSHA256(secret[:], []byte(strings.Join(pairs, "\n"))))}
	for k, v := range fields {
		out[k] = v
	}
	return out
}

func TestValidateTelegramLogin(t *testing.T) {
	const token = "123456:TEST"
	now := time.Unix(1_800_000_000, 0)
	fields := map[string]string{
		"id": "42", "first_name": "Иван", "username": "ivan",
		"auth_date": strconv.FormatInt(now.Add(-time.Minute).Unix(), 10),
	}

	u, err := ValidateTelegramLogin(signWidget(fields, token), token, TelegramMaxAge, now)
	if err != nil || u.ID != 42 || u.FirstName != "Иван" || u.Username != "ivan" {
		t.Fatalf("valid: %+v %v", u, err)
	}
	if _, err := ValidateTelegramLogin(signWidget(fields, "other:token"), token, TelegramMaxAge, now); err == nil {
		t.Fatal("wrong bot token accepted")
	}
	tampered := signWidget(fields, token)
	tampered["id"] = "1"
	if _, err := ValidateTelegramLogin(tampered, token, TelegramMaxAge, now); err == nil {
		t.Fatal("tampered data accepted")
	}
	if _, err := ValidateTelegramLogin(signWidget(fields, token), token, TelegramMaxAge, now.Add(time.Hour)); err == nil {
		t.Fatal("stale login accepted")
	}
	extra := map[string]string{"evil": "1"}
	for k, v := range fields {
		extra[k] = v
	}
	if _, err := ValidateTelegramLogin(signWidget(extra, token), token, TelegramMaxAge, now); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err := ValidateTelegramLogin(signWidget(fields, token), "", TelegramMaxAge, now); err == nil {
		t.Fatal("accepted with Telegram login disabled")
	}
}

func TestResolveTelegramBotName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bot123:ABC/getMe" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"is_bot":true,"username":"cards_bot"}}`))
	}))
	defer srv.Close()

	s := &Service{TelegramToken: "123:ABC"}
	if s.TelegramBotName() != "" {
		t.Fatal("name must be empty before getMe")
	}
	s.ResolveTelegramBotName(context.Background(), srv.URL)
	if got := s.TelegramBotName(); got != "cards_bot" {
		t.Fatalf("got %q", got)
	}
}
