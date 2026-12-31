package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/repository"
)

type passwordChangeService struct {
	users     *repository.UserStore
	revoked   *repository.RevokedTokenStore
	auth      *loginService
	attempts  passwordAttemptLimiter
	jwtSecret []byte
	minAge    time.Duration
	maxAge    time.Duration
}

type passwordChangeRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
	ConfirmPassword string `json:"confirmPassword"`
}

type passwordStatusResponse struct {
	ChangedAt   time.Time  `json:"changedAt"`
	CanChangeAt time.Time  `json:"canChangeAt"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	MustChange  bool       `json:"mustChange"`
}

func (s *passwordChangeService) status(u *model.User, now time.Time) passwordStatusResponse {
	setAt := u.PasswordSetAt()
	res := passwordStatusResponse{
		ChangedAt:   setAt,
		CanChangeAt: setAt.Add(s.minAge),
		MustChange:  u.PasswordExpired(now, s.maxAge),
	}
	if u.MustChangePassword {
		res.CanChangeAt = setAt
	}
	if s.maxAge > 0 {
		expiresAt := setAt.Add(s.maxAge)
		res.ExpiresAt = &expiresAt
	}
	return res
}

func (s *passwordChangeService) currentUser(w http.ResponseWriter, r *http.Request) (*model.User, bool) {
	return s.findUser(w, r, false)
}

func (s *passwordChangeService) findUser(w http.ResponseWriter, r *http.Request, allowExpiredPassword bool) (*model.User, bool) {
	session, err := authenticateActive(r, s.jwtSecret, s.revoked)
	if errors.Is(err, errUnauthenticated) {
		writeUnauthenticated(w)
		return nil, false
	}
	if err != nil {
		internalError(w, "check session", err)
		return nil, false
	}
	user, err := s.users.FindByID(r.Context(), session.UserID)
	if errors.Is(err, model.ErrUserNotFound) {
		writeUnauthenticated(w)
		return nil, false
	}
	if err != nil {
		internalError(w, "load user", err)
		return nil, false
	}
	if user.Status != model.StatusActive {
		writeUnauthenticated(w)
		return nil, false
	}
	if issuedBeforePasswordChange(user, session.IssuedAt) {
		logOldSession(user.ID)
		writeUnauthenticated(w)
		return nil, false
	}
	if !allowExpiredPassword && passwordChangeRequired(user, session.MagicLink, time.Now().UTC(), s.maxAge) {
		logExpiredPassword(user.ID)
		httpx.WriteJSON(w, http.StatusForbidden, errorBody{
			Error:   "PASSWORD_CHANGE_REQUIRED",
			Message: "Your password has expired, please change it to continue",
		})
		return nil, false
	}
	return user, true
}

func (s *passwordChangeService) getStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := s.findUser(w, r, true)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.status(user, time.Now().UTC()))
}

func (s *passwordChangeService) change(w http.ResponseWriter, r *http.Request) {
	user, ok := s.findUser(w, r, true)
	if !ok {
		return
	}

	var req passwordChangeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen)).Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "Request body must be valid JSON"})
		return
	}

	now := time.Now().UTC()
	status := s.status(user, now)
	if now.Before(status.CanChangeAt) {
		httpx.WriteJSON(w, http.StatusForbidden, map[string]any{
			"error":       "PASSWORD_TOO_RECENT",
			"message":     "Your password was changed less than a day ago. You can change it again later.",
			"canChangeAt": status.CanChangeAt,
		})
		return
	}

	fields := map[string]string{}
	if req.CurrentPassword == "" {
		fields["currentPassword"] = "Current password is required"
	}
	if req.NewPassword == "" {
		fields["newPassword"] = "New password is required"
	} else if msg := model.PasswordWeakness(req.NewPassword); msg != "" {
		fields["newPassword"] = msg
	} else if req.NewPassword == req.CurrentPassword {
		fields["newPassword"] = "New password must be different from the current one"
	}
	if req.ConfirmPassword == "" {
		fields["confirmPassword"] = "Please confirm your new password"
	} else if req.NewPassword != req.ConfirmPassword {
		fields["confirmPassword"] = "Passwords do not match"
	}
	if len(fields) > 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, validationErrorBody{
			Error:   "VALIDATION_ERROR",
			Message: "Some fields are invalid",
			Fields:  fields,
		})
		return
	}

	attempt, err := s.attempts.Take(r.Context(), user.Email, now)
	if err != nil {
		internalError(w, "count password attempt", err)
		return
	}
	if attempt.Blocked {
		log.Printf("event=password_change_failed at=%s reason=locked user_id=%s", now.Format(time.RFC3339), user.ID)
		writePasswordLocked(w, attempt.Until, now)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)) != nil {
		log.Printf("event=password_change_failed at=%s reason=wrong_current_password user_id=%s",
			now.Format(time.RFC3339), user.ID)
		if attempt.Last {
			logPasswordLocked(user.ID, attempt.Until)
		}
		httpx.WriteJSON(w, http.StatusBadRequest, validationErrorBody{
			Error:   "INVALID_CURRENT_PASSWORD",
			Message: "Current password is incorrect",
			Fields:  map[string]string{"currentPassword": "Current password is incorrect"},
		})
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		internalError(w, "hash password", err)
		return
	}
	user.PasswordChangedAt = now
	user.MustChangePassword = false
	session, err := s.auth.issueSession(user, now, false)
	if err != nil {
		internalError(w, "issue session", err)
		return
	}
	if err := s.users.SetPassword(r.Context(), user.ID, string(passwordHash), now); err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			writeUnauthenticated(w)
			return
		}
		internalError(w, "set password", err)
		return
	}

	if err := s.attempts.Reset(r.Context(), user.Email); err != nil {
		log.Printf("reset password attempts for user %s: %v", user.ID, err)
	}

	log.Printf("password changed for user %s", user.ID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Your password has been changed and other devices have been signed out.",
		"session": session,
		"status":  s.status(user, now),
	})
}
