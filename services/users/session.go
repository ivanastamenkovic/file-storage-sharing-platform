package main

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/auth"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
)

var errUnauthenticated = errors.New("missing or invalid session")

func writeUnauthenticated(w http.ResponseWriter) {
	httpx.WriteJSON(w, http.StatusUnauthorized, errorBody{
		Error:   "UNAUTHENTICATED",
		Message: "Your session has expired, please sign in again",
	})
}

func authenticateActive(r *http.Request, secret []byte, revoked *revokedTokenStore) (auth.Session, error) {
	session, err := auth.Authenticate(r, secret)
	if err != nil {
		return auth.Session{}, errUnauthenticated
	}

	isRevoked, err := revoked.IsRevoked(r.Context(), session.JTI)
	if err != nil {
		return auth.Session{}, err
	}
	if isRevoked {
		log.Printf("event=session_rejected reason=revoked at=%s user_id=%s",
			time.Now().UTC().Format(time.RFC3339), session.UserID)
		return auth.Session{}, errUnauthenticated
	}
	return session, nil
}
