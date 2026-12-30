// Package auth validates the session tokens issued by the Users service.
package auth

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const SessionIssuer = "users-service"

var (
	ErrMissingToken = errors.New("missing token")
	ErrExpiredToken = errors.New("expired token")
	ErrInvalidToken = errors.New("invalid token")
)

type Claims struct {
	Email     string `json:"email"`
	MagicLink bool   `json:"magicLink,omitempty"`
	jwt.RegisteredClaims
}

type Session struct {
	UserID    string
	JTI       string
	IssuedAt  time.Time
	ExpiresAt time.Time
	MagicLink bool
}

func Authenticate(r *http.Request, secret []byte) (Session, error) {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	raw = strings.TrimSpace(raw)
	if !ok || raw == "" {
		return Session{}, ErrMissingToken
	}

	var claims Claims
	_, err := jwt.ParseWithClaims(raw, &claims,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(SessionIssuer),
		jwt.WithExpirationRequired(),
	)
	if errors.Is(err, jwt.ErrTokenExpired) {
		return Session{}, ErrExpiredToken
	}
	if err != nil || claims.Subject == "" || claims.ID == "" || claims.IssuedAt == nil || claims.ExpiresAt == nil {
		return Session{}, ErrInvalidToken
	}
	return Session{
		UserID:    claims.Subject,
		JTI:       claims.ID,
		IssuedAt:  claims.IssuedAt.Time,
		ExpiresAt: claims.ExpiresAt.Time,
		MagicLink: claims.MagicLink,
	}, nil
}
