package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Keys are derived from one server secret so that a single value has to be configured (or generated).
type Keys struct {
	access []byte
}

func NewKeys(secret string) Keys {
	return Keys{access: hmacSHA256([]byte(secret), []byte("access-token"))}
}

// GenerateSecret returns a random secret suitable for NewKeys.
func GenerateSecret() (string, error) {
	return randomToken(32)
}

type accessClaims struct {
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

const issuer = "englishcards"

// IssueAccess returns a short-lived JWT for the user and session.
func (k Keys) IssueAccess(userID int64, sessionID string, now time.Time, ttl time.Duration) (string, error) {
	claims := accessClaims{
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(k.access)
}

var ErrBadToken = errors.New("invalid access token")

// ParseAccess validates the JWT and returns the user id.
func (k Keys) ParseAccess(token string, now time.Time) (int64, error) {
	var claims accessClaims
	_, err := jwt.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) { return k.access, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrBadToken, err)
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrBadToken
	}
	return id, nil
}

// NewRefreshToken returns an opaque random token and the hash stored in the database.
func NewRefreshToken() (token string, hash []byte, err error) {
	token, err = randomToken(32)
	if err != nil {
		return "", nil, err
	}
	return token, HashRefresh(token), nil
}

func HashRefresh(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hmacSHA256(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}
