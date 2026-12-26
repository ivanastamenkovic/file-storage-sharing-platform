package main

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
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
	httpx.WriteJSON(w, http.StatusUnauthorized, errorBody{
		Error:   "UNAUTHENTICATED",
		Message: "Your session has expired, please sign in again",
	})
}

func authenticateActive(r *http.Request, secret []byte, revoked *revokedTokenStore) (sessionInfo, error) {
	session, err := authenticate(r, secret)
	if err != nil {
		return sessionInfo{}, err
	}

	isRevoked, err := revoked.IsRevoked(r.Context(), session.JTI)
	if err != nil {
		return sessionInfo{}, err
	}
	if isRevoked {
		log.Printf("event=session_rejected reason=revoked at=%s user_id=%s",
			time.Now().UTC().Format(time.RFC3339), session.UserID)
		return sessionInfo{}, errUnauthenticated
	}
	return session, nil
}
