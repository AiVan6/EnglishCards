package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TGUser is the user object from Telegram WebApp initData.
type TGUser struct {
	ID              int64  `json:"id"`
	FirstName       string `json:"first_name"`
	LastName        string `json:"last_name"`
	Username        string `json:"username"`
	LanguageCode    string `json:"language_code"`
	AllowsWriteToPM bool   `json:"allows_write_to_pm"`
}

var (
	ErrNoHash      = errors.New("initData: hash is missing")
	ErrBadHash     = errors.New("initData: signature mismatch")
	ErrExpired     = errors.New("initData: expired")
	ErrNoUser      = errors.New("initData: user is missing")
	ErrBadAuthDate = errors.New("initData: bad auth_date")
)

// ValidateInitData checks the initData signature as described in
// https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app
func ValidateInitData(initData, botToken string, maxAge time.Duration, now time.Time) (TGUser, error) {
	var user TGUser
	vals, err := url.ParseQuery(initData)
	if err != nil {
		return user, err
	}
	hash := vals.Get("hash")
	if hash == "" {
		return user, ErrNoHash
	}

	pairs := make([]string, 0, len(vals))
	for k, v := range vals {
		if k == "hash" {
			continue
		}
		pairs = append(pairs, k+"="+v[0])
	}
	sort.Strings(pairs)
	dataCheck := strings.Join(pairs, "\n")

	secret := hmacSHA256([]byte("WebAppData"), []byte(botToken))
	expected := hex.EncodeToString(hmacSHA256(secret, []byte(dataCheck)))
	if !hmac.Equal([]byte(expected), []byte(hash)) {
		return user, ErrBadHash
	}

	authDate, err := strconv.ParseInt(vals.Get("auth_date"), 10, 64)
	if err != nil {
		return user, ErrBadAuthDate
	}
	if maxAge > 0 && now.Sub(time.Unix(authDate, 0)) > maxAge {
		return user, ErrExpired
	}

	raw := vals.Get("user")
	if raw == "" {
		return user, ErrNoUser
	}
	if err := json.Unmarshal([]byte(raw), &user); err != nil || user.ID == 0 {
		return user, ErrNoUser
	}
	return user, nil
}

func hmacSHA256(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}
