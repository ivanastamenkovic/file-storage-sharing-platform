package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const sessionIssuer = "users-service"

var errUnauthenticated = errors.New("missing or invalid session")

type sessionInfo struct {
	UserID    string
	JTI       string
	ExpiresAt time.Time
}

func authenticate(r *http.Request, secret []byte) (sessionInfo, error) {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	raw = strings.TrimSpace(raw)
	if !ok || raw == "" {
		return sessionInfo{}, errUnauthenticated
	}

	var claims sessionClaims
	_, err := jwt.ParseWithClaims(raw, &claims,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(sessionIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || claims.Subject == "" || claims.ID == "" || claims.ExpiresAt == nil {
		return sessionInfo{}, errUnauthenticated
	}
	return sessionInfo{
		UserID:    claims.Subject,
		JTI:       claims.ID,
		ExpiresAt: claims.ExpiresAt.Time,
	}, nil
}

func writeUnauthenticated(w http.ResponseWriter) {
	writeJSON(w, http.StatusUnauthorized, errorBody{
		Error:   "UNAUTHENTICATED",
		Message: "Your session has expired, please sign in again",
	})
}