package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/mail"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/repository"
)

const passwordResetGenericMessage = "If an account with this email exists, we sent a link to reset the password."

type passwordResetService struct {
	users      *repository.UserStore
	tokens     *repository.AuthTokenStore
	attempts   passwordAttemptLimiter
	mailer     *mail.SMTPMailer
	appBaseURL string
	tokenTTL   time.Duration
	cooldown   time.Duration
}

type passwordResetRequest struct {
	Email string `json:"email"`
}

type passwordResetConfirmRequest struct {
	Token           string `json:"token"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirmPassword"`
}

func (s *passwordResetService) request(w http.ResponseWriter, r *http.Request) {
	var req passwordResetRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen)).Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "Request body must be valid JSON"})
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if msg := model.EmailProblem(email); msg != "" {
		httpx.WriteJSON(w, http.StatusBadRequest, validationErrorBody{
			Error:   "VALIDATION_ERROR",
			Message: "Some fields are invalid",
			Fields:  map[string]string{"email": msg},
		})
		return
	}

	go s.process(email)

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": passwordResetGenericMessage})
}

func (s *passwordResetService) process(email string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	user, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, model.ErrUserNotFound) {
		log.Printf("password reset requested for an unknown account")
		return
	}
	if err != nil {
		log.Printf("password reset: find user: %v", err)
		return
	}
	if user.Status != model.StatusActive {
		log.Printf("password reset requested for inactive account %s", user.ID)
		return
	}

	now := time.Now().UTC()
	if s.cooldown > 0 {
		recent, err := s.tokens.CreatedSince(ctx, user.ID, model.TokenPasswordReset, now.Add(-s.cooldown))
		if err != nil {
			log.Printf("password reset: cooldown check for user %s: %v", user.ID, err)
			return
		}
		if recent {
			log.Printf("password reset for user %s skipped: cooldown", user.ID)
			return
		}
	}

	if err := s.tokens.InvalidateUnused(ctx, user.ID, model.TokenPasswordReset); err != nil {
		log.Printf("password reset: invalidate old tokens for user %s: %v", user.ID, err)
		return
	}

	token, tokenHash, err := model.NewToken()
	if err != nil {
		log.Printf("password reset: generate token: %v", err)
		return
	}
	if err := s.tokens.Create(ctx, &model.AuthToken{
		TokenHash: tokenHash,
		UserID:    user.ID,
		Type:      model.TokenPasswordReset,
		ExpiresAt: now.Add(s.tokenTTL),
		CreatedAt: now,
	}); err != nil {
		log.Printf("password reset: store token for user %s: %v", user.ID, err)
		return
	}

	link := s.appBaseURL + "/reset-password?token=" + token
	if err := s.mailer.SendPasswordReset(user.Email, user.FirstName, link, s.tokenTTL); err != nil {
		log.Printf("password reset: send email to user %s: %v", user.ID, err)
		return
	}
	log.Printf("password reset link sent to user %s", user.ID)
}

func (s *passwordResetService) confirm(w http.ResponseWriter, r *http.Request) {
	var req passwordResetConfirmRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen)).Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "Request body must be valid JSON"})
		return
	}

	token := strings.TrimSpace(req.Token)
	if token == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "A reset token is required"})
		return
	}

	fields := map[string]string{}
	if req.Password == "" {
		fields["password"] = "Password is required"
	} else if msg := model.PasswordWeakness(req.Password); msg != "" {
		fields["password"] = msg
	}
	if req.ConfirmPassword == "" {
		fields["confirmPassword"] = "Please confirm your password"
	} else if req.Password != req.ConfirmPassword {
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

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		internalError(w, "hash password", err)
		return
	}

	now := time.Now().UTC()
	userID, err := s.tokens.Consume(r.Context(), model.HashToken(token), model.TokenPasswordReset, now)
	switch {
	case errors.Is(err, model.ErrAuthTokenInvalid):
		log.Printf("password reset: invalid or used token")
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{
			Error:   "INVALID_TOKEN",
			Message: "This reset link is invalid or has already been used",
		})
		return
	case errors.Is(err, model.ErrAuthTokenExpired):
		log.Printf("password reset: expired token")
		httpx.WriteJSON(w, http.StatusGone, errorBody{
			Error:   "TOKEN_EXPIRED",
			Message: "This reset link has expired",
		})
		return
	case err != nil:
		internalError(w, "consume reset token", err)
		return
	}

	if err := s.users.SetPassword(r.Context(), userID, string(passwordHash), now); err != nil {
		internalError(w, "set password", err)
		return
	}

	if err := s.tokens.InvalidateUnused(r.Context(), userID, model.TokenPasswordReset); err != nil {
		log.Printf("password reset: cleanup tokens for user %s: %v", userID, err)
	}

	if user, err := s.users.FindByID(r.Context(), userID); err != nil {
		log.Printf("password reset: load user %s: %v", userID, err)
	} else if err := s.attempts.Reset(r.Context(), user.Email); err != nil {
		log.Printf("password reset: reset attempts for user %s: %v", userID, err)
	}

	log.Printf("password reset completed for user %s", userID)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"message": "Your password has been changed. You can now sign in.",
	})
}
