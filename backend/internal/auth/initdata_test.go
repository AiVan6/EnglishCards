package auth

import (
	"encoding/hex"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

const testToken = "123456:TEST-TOKEN"

// sign builds initData the same way Telegram does.
func sign(t *testing.T, fields map[string]string, token string) string {
	t.Helper()
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, k+"="+fields[k])
	}
	secret := hmacSHA256([]byte("WebAppData"), []byte(token))
	hash := hex.EncodeToString(hmacSHA256(secret, []byte(strings.Join(pairs, "\n"))))

	v := url.Values{}
	for k, val := range fields {
		v.Set(k, val)
	}
	v.Set("hash", hash)
	return v.Encode()
}

func TestValidateInitData(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	fields := map[string]string{
		"auth_date": strconv.FormatInt(now.Add(-time.Minute).Unix(), 10),
		"query_id":  "AAH",
		"user":      `{"id":42,"first_name":"Иван","username":"ivan","allows_write_to_pm":true}`,
	}

	t.Run("valid", func(t *testing.T) {
		u, err := ValidateInitData(sign(t, fields, testToken), testToken, time.Hour, now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if u.ID != 42 || u.FirstName != "Иван" || !u.AllowsWriteToPM {
			t.Fatalf("bad user: %+v", u)
		}
	})

	t.Run("wrong token", func(t *testing.T) {
		_, err := ValidateInitData(sign(t, fields, "other:token"), testToken, time.Hour, now)
		if err != ErrBadHash {
			t.Fatalf("want ErrBadHash, got %v", err)
		}
	})

	t.Run("tampered user", func(t *testing.T) {
		data := sign(t, fields, testToken)
		vals, _ := url.ParseQuery(data)
		vals.Set("user", `{"id":1,"first_name":"Hacker"}`)
		_, err := ValidateInitData(vals.Encode(), testToken, time.Hour, now)
		if err != ErrBadHash {
			t.Fatalf("want ErrBadHash, got %v", err)
		}
	})

	t.Run("expired", func(t *testing.T) {
		_, err := ValidateInitData(sign(t, fields, testToken), testToken, time.Second, now)
		if err != ErrExpired {
			t.Fatalf("want ErrExpired, got %v", err)
		}
	})

	t.Run("no hash", func(t *testing.T) {
		_, err := ValidateInitData("auth_date=1&user=%7B%7D", testToken, time.Hour, now)
		if err != ErrNoHash {
			t.Fatalf("want ErrNoHash, got %v", err)
		}
	})
}
