package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/repository"
)

const maxJTILen = 128

type sessionCheckService struct {
	revoked *repository.RevokedTokenStore
	users   *repository.UserStore
	maxAge  time.Duration
}

func (s *sessionCheckService) check(w http.ResponseWriter, r *http.Request) {
	jti := r.PathValue("jti")
	if jti == "" || len(jti) > maxJTILen {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_JTI", Message: "Token id is not valid"})
		return
	}
	userID := r.URL.Query().Get("userId")
	issuedAt, err := strconv.ParseInt(r.URL.Query().Get("issuedAt"), 10, 64)
	if userID == "" || err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_SESSION", Message: "User id and issue time are required"})
		return
	}

	revoked, err := s.revoked.IsRevoked(r.Context(), jti)
	if err != nil {
		internalError(w, "check revoked session", err)
		return
	}
	passwordExpired := false
	if !revoked {
		user, err := s.users.FindByID(r.Context(), userID)
		if err != nil && !errors.Is(err, model.ErrUserNotFound) {
			internalError(w, "load session user", err)
			return
		}
		switch {
		case user == nil || user.Status != model.StatusActive:
			revoked = true
		case issuedBeforePasswordChange(user, time.Unix(issuedAt, 0)):
			logOldSession(user.ID)
			revoked = true
		case passwordChangeRequired(user, r.URL.Query().Get("magicLink") == "true", time.Now().UTC(), s.maxAge):
			logExpiredPassword(user.ID)
			passwordExpired = true
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"revoked": revoked, "passwordExpired": passwordExpired})
}
