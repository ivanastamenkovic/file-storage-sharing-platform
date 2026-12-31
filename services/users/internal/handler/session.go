package handler

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/auth"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/repository"
)

var errUnauthenticated = errors.New("missing or invalid session")

func writeUnauthenticated(w http.ResponseWriter) {
	httpx.WriteJSON(w, http.StatusUnauthorized, errorBody{
		Error:   "UNAUTHENTICATED",
		Message: "Your session has expired, please sign in again",
	})
}

func logRejectedToken(r *http.Request, err error) {
	reason := "invalid_token"
	switch {
	case errors.Is(err, auth.ErrMissingToken):
		reason = "missing_token"
	case errors.Is(err, auth.ErrExpiredToken):
		reason = "expired_token"
	}
	log.Printf("event=session_rejected reason=%s at=%s method=%s path=%q",
		reason, time.Now().UTC().Format(time.RFC3339), r.Method, r.URL.Path)
}

func issuedBeforePasswordChange(u *model.User, issuedAt time.Time) bool {
	return issuedAt.Before(u.PasswordSetAt().Truncate(time.Second))
}

func logOldSession(userID string) {
	log.Printf("event=session_rejected reason=password_changed at=%s user_id=%s",
		time.Now().UTC().Format(time.RFC3339), userID)
}

func passwordChangeRequired(u *model.User, magicLink bool, now time.Time, maxAge time.Duration) bool {
	return !magicLink && u.PasswordExpired(now, maxAge)
}

func logExpiredPassword(userID string) {
	log.Printf("event=session_rejected reason=password_expired at=%s user_id=%s",
		time.Now().UTC().Format(time.RFC3339), userID)
}

func authenticateActive(r *http.Request, secret []byte, revoked *repository.RevokedTokenStore) (auth.Session, error) {
	session, err := auth.Authenticate(r, secret)
	if err != nil {
		logRejectedToken(r, err)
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
