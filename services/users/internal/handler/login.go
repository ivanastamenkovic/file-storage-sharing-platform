package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/auth"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/mail"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/repository"
)

type loginService struct {
	users                  *repository.UserStore
	challenges             *repository.ChallengeStore
	attempts               passwordAttemptLimiter
	mailer                 *mail.SMTPMailer
	otpTTL                 time.Duration
	otpMaxAttempts         int
	jwtSecret              []byte
	sessionTTL             time.Duration
	passwordMaxAge         time.Duration
	passwordExpiredLockout time.Duration
	dummyHash              []byte
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	ChallengeID      string `json:"challengeId"`
	ExpiresInSeconds int    `json:"expiresInSeconds"`
	Message          string `json:"message"`
}

type verifyRequest struct {
	ChallengeID string `json:"challengeId"`
	OTP         string `json:"otp"`
}

type sessionUser struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Role      string `json:"role"`
}

type sessionResponse struct {
	Token              string      `json:"token"`
	TokenType          string      `json:"tokenType"`
	ExpiresAt          time.Time   `json:"expiresAt"`
	MustChangePassword bool        `json:"mustChangePassword"`
	User               sessionUser `json:"user"`
}

func logLoginAttempt(step, result, reason, userID string) {
	log.Printf("event=login_attempt at=%s step=%s result=%s reason=%s user_id=%s",
		time.Now().UTC().Format(time.RFC3339), step, result, reason, userID)
}

func (s *loginService) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen)).Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "Request body must be valid JSON"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "VALIDATION_ERROR", Message: "Email and password are required"})
		return
	}

	attemptedAt := time.Now().UTC()
	attempt, err := s.attempts.Take(r.Context(), email, attemptedAt)
	if err != nil {
		internalError(w, "count password attempt", err)
		return
	}
	if attempt.Blocked {
		logLoginAttempt("password", "failure", "locked", "")
		writePasswordLocked(w, attempt.Until, attemptedAt)
		return
	}

	user, err := s.users.FindByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, model.ErrUserNotFound) {
		internalError(w, "find user", err)
		return
	}

	hash := s.dummyHash
	if user != nil {
		hash = []byte(user.PasswordHash)
	}
	passwordOK := bcrypt.CompareHashAndPassword(hash, []byte(req.Password)) == nil
	if user == nil || !passwordOK {
		userID := ""
		reason := "unknown_account"
		if user != nil {
			userID = user.ID
			reason = "wrong_password"
		}
		logLoginAttempt("password", "failure", reason, userID)
		if attempt.Last {
			logPasswordLocked(userID, attempt.Until)
		}
		httpx.WriteJSON(w, http.StatusUnauthorized, errorBody{
			Error:   "INVALID_CREDENTIALS",
			Message: "Email or password is incorrect",
		})
		return
	}
	if err := s.attempts.Reset(r.Context(), email); err != nil {
		internalError(w, "reset password attempts", err)
		return
	}

	if user.Status != model.StatusActive {
		logLoginAttempt("password", "failure", "inactive_account", user.ID)
		httpx.WriteJSON(w, http.StatusForbidden, errorBody{
			Error:   "ACCOUNT_NOT_CONFIRMED",
			Message: "Your account is not confirmed yet. Check your email for the confirmation link.",
		})
		return
	}

	now := time.Now().UTC()
	if blockedUntil, blocked := s.expiredLockoutEnd(user, now); blocked {
		log.Printf("event=login_blocked reason=password_expired user_id=%s at=%s password_expired_at=%s blocked_until=%s",
			user.ID,
			now.Format(time.RFC3339),
			user.PasswordSetAt().Add(s.passwordMaxAge).UTC().Format(time.RFC3339),
			blockedUntil.UTC().Format(time.RFC3339),
		)
		httpx.WriteJSON(w, http.StatusForbidden, map[string]any{
			"error":        "PASSWORD_EXPIRED",
			"message":      "Your password has expired and sign-in is temporarily blocked. Reset your password or recover your account with a magic link.",
			"blockedUntil": blockedUntil,
		})
		return
	}

	challengeID, _, err := model.NewToken()
	if err != nil {
		internalError(w, "generate challenge", err)
		return
	}
	otp, err := model.NewOTP()
	if err != nil {
		internalError(w, "generate otp", err)
		return
	}

	now = time.Now().UTC()
	if err := s.challenges.Create(r.Context(), &model.LoginChallenge{
		ID:        challengeID,
		UserID:    user.ID,
		OTPHash:   model.HashOTP(challengeID, otp),
		ExpiresAt: now.Add(s.otpTTL),
		CreatedAt: now,
	}); err != nil {
		internalError(w, "create challenge", err)
		return
	}

	if err := s.mailer.SendLoginCode(user.Email, user.FirstName, otp, s.otpTTL); err != nil {
		log.Printf("send login code to user %s: %v", user.ID, err)
		httpx.WriteJSON(w, http.StatusBadGateway, errorBody{
			Error:   "EMAIL_DELIVERY_FAILED",
			Message: "We could not send your login code, please try again later",
		})
		return
	}

	logLoginAttempt("password", "success", "code_sent", user.ID)
	httpx.WriteJSON(w, http.StatusOK, loginResponse{
		ChallengeID:      challengeID,
		ExpiresInSeconds: int(s.otpTTL.Seconds()),
		Message:          "We sent a one-time code to your email.",
	})
}

func (s *loginService) verify(w http.ResponseWriter, r *http.Request) {
	var req verifyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen)).Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "Request body must be valid JSON"})
		return
	}
	otp := strings.TrimSpace(req.OTP)
	if req.ChallengeID == "" || otp == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "VALIDATION_ERROR", Message: "The one-time code is required"})
		return
	}

	userID, attemptsLeft, err := s.challenges.Consume(r.Context(), req.ChallengeID, otp, time.Now().UTC(), s.otpMaxAttempts)
	switch {
	case errors.Is(err, model.ErrOTPExpired):
		logLoginAttempt("otp", "failure", "expired_code", "")
		httpx.WriteJSON(w, http.StatusGone, errorBody{Error: "OTP_EXPIRED", Message: "This code has expired. Sign in again to get a new one."})
		return
	case errors.Is(err, model.ErrOTPTooManyAttempt):
		logLoginAttempt("otp", "failure", "too_many_attempts", "")
		httpx.WriteJSON(w, http.StatusTooManyRequests, errorBody{Error: "TOO_MANY_ATTEMPTS", Message: "Too many wrong codes. Sign in again to get a new one."})
		return
	case errors.Is(err, model.ErrOTPInvalid):
		logLoginAttempt("otp", "failure", "invalid_code", "")
		httpx.WriteJSON(w, http.StatusUnauthorized, map[string]any{
			"error":        "INVALID_OTP",
			"message":      "The code is invalid or has already been used",
			"attemptsLeft": attemptsLeft,
		})
		return
	case err != nil:
		internalError(w, "consume challenge", err)
		return
	}

	user, err := s.users.FindByID(r.Context(), userID)
	if err != nil {
		internalError(w, "load user", err)
		return
	}
	if user.Status != model.StatusActive {
		logLoginAttempt("otp", "failure", "inactive_account", user.ID)
		httpx.WriteJSON(w, http.StatusForbidden, errorBody{Error: "ACCOUNT_NOT_CONFIRMED", Message: "Your account is not confirmed yet"})
		return
	}

	resp, err := s.issueSession(user, time.Now().UTC(), false)
	if err != nil {
		internalError(w, "issue session", err)
		return
	}
	logLoginAttempt("otp", "success", "session_issued", user.ID)
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (s *loginService) issueSession(user *model.User, now time.Time, magicLink bool) (sessionResponse, error) {
	expiresAt := now.Add(s.sessionTTL)
	jti, _, err := model.NewToken()
	if err != nil {
		return sessionResponse{}, err
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, auth.Claims{
		Email:     user.Email,
		MagicLink: magicLink,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			Issuer:    auth.SessionIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			ID:        jti,
		},
	}).SignedString(s.jwtSecret)
	if err != nil {
		return sessionResponse{}, err
	}

	return sessionResponse{
		Token:              token,
		TokenType:          "Bearer",
		ExpiresAt:          expiresAt,
		MustChangePassword: passwordChangeRequired(user, magicLink, now, s.passwordMaxAge),
		User: sessionUser{
			ID:        user.ID,
			Email:     user.Email,
			FirstName: user.FirstName,
			LastName:  user.LastName,
			Role:      user.EffectiveRole(),
		},
	}, nil
}

func (s *loginService) expiredLockoutEnd(u *model.User, now time.Time) (time.Time, bool) {
	if s.passwordMaxAge <= 0 || s.passwordExpiredLockout <= 0 {
		return time.Time{}, false
	}
	expiresAt := u.PasswordSetAt().Add(s.passwordMaxAge)
	blockedUntil := expiresAt.Add(s.passwordExpiredLockout)
	if now.Before(expiresAt) || !now.Before(blockedUntil) {
		return time.Time{}, false
	}
	return blockedUntil, true
}
