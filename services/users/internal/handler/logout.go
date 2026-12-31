package handler

import (
	"log"
	"net/http"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/auth"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/repository"
)

type logoutService struct {
	revoked   *repository.RevokedTokenStore
	jwtSecret []byte
}

func (s *logoutService) logout(w http.ResponseWriter, r *http.Request) {
	session, err := auth.Authenticate(r, s.jwtSecret)
	if err != nil {
		logRejectedToken(r, err)
		writeUnauthenticated(w)
		return
	}

	now := time.Now().UTC()
	if err := s.revoked.Revoke(r.Context(), session.JTI, session.UserID, session.ExpiresAt, now); err != nil {
		internalError(w, "revoke session", err)
		return
	}

	log.Printf("event=logout at=%s user_id=%s", now.Format(time.RFC3339), session.UserID)
	w.WriteHeader(http.StatusNoContent)
}
