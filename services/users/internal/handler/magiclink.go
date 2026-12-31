package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/mail"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/repository"
)

const magicLinkGenericMessage = "If an account with this email exists, we sent a sign-in link."

type magicLinkService struct {
	users      *repository.UserStore
	tokens     *repository.AuthTokenStore
	mailer     *mail.SMTPMailer
	auth       *loginService
	appBaseURL string
	tokenTTL   time.Duration
	cooldown   time.Duration
}

type magicLinkRequest struct {
	Email string `json:"email"`
}

type magicLinkVerifyRequest struct {
	Token string `json:"token"`
}

func (s *magicLinkService) request(w http.ResponseWriter, r *http.Request) {
	var req magicLinkRequest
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

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": magicLinkGenericMessage})
}

func logMagicLinkRequest(tokenCreated bool, reason string) {
	log.Printf("event=magic_link_request at=%s token_created=%t reason=%s",
		time.Now().UTC().Format(time.RFC3339), tokenCreated, reason)
}

func logMagicLinkUse(result, userID string) {
	log.Printf("event=magic_link_use at=%s result=%s user_id=%s",
		time.Now().UTC().Format(time.RFC3339), result, userID)
}

func (s *magicLinkService) process(email string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	user, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, model.ErrUserNotFound) {
		logMagicLinkRequest(false, "unknown_account")
		return
	}
	if err != nil {
		log.Printf("magic link: find user: %v", err)
		logMagicLinkRequest(false, "lookup_error")
		return
	}
	if user.Status != model.StatusActive {
		logMagicLinkRequest(false, "inactive_account")
		return
	}

	now := time.Now().UTC()
	if s.cooldown > 0 {
		recent, err := s.tokens.CreatedSince(ctx, user.ID, model.TokenMagicLink, now.Add(-s.cooldown))
		if err != nil {
			log.Printf("magic link: cooldown check for user %s: %v", user.ID, err)
			logMagicLinkRequest(false, "cooldown_check_error")
			return
		}
		if recent {
			logMagicLinkRequest(false, "cooldown")
			return
		}
	}

	if err := s.tokens.InvalidateUnused(ctx, user.ID, model.TokenMagicLink); err != nil {
		log.Printf("magic link: invalidate old tokens for user %s: %v", user.ID, err)
		logMagicLinkRequest(false, "invalidate_error")
		return
	}

	token, tokenHash, err := model.NewToken()
	if err != nil {
		log.Printf("magic link: generate token: %v", err)
		logMagicLinkRequest(false, "token_error")
		return
	}
	if err := s.tokens.Create(ctx, &model.AuthToken{
		TokenHash: tokenHash,
		UserID:    user.ID,
		Type:      model.TokenMagicLink,
		ExpiresAt: now.Add(s.tokenTTL),
		CreatedAt: now,
	}); err != nil {
		log.Printf("magic link: store token for user %s: %v", user.ID, err)
		logMagicLinkRequest(false, "store_error")
		return
	}
	logMagicLinkRequest(true, "ok")

	link := s.appBaseURL + "/magic-link?token=" + token
	if err := s.mailer.SendMagicLink(user.Email, user.FirstName, link, s.tokenTTL); err != nil {
		log.Printf("magic link: send email to user %s: %v", user.ID, err)
	}
}

func (s *magicLinkService) verify(w http.ResponseWriter, r *http.Request) {
	var req magicLinkVerifyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen)).Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "Request body must be valid JSON"})
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "A magic link token is required"})
		return
	}

	now := time.Now().UTC()
	userID, err := s.tokens.Consume(r.Context(), model.HashToken(token), model.TokenMagicLink, now)
	switch {
	case errors.Is(err, model.ErrAuthTokenInvalid):
		logMagicLinkUse("invalid_or_used", "")
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{
			Error:   "INVALID_TOKEN",
			Message: "This sign-in link is invalid or has already been used",
		})
		return
	case errors.Is(err, model.ErrAuthTokenExpired):
		logMagicLinkUse("expired", "")
		httpx.WriteJSON(w, http.StatusGone, errorBody{
			Error:   "TOKEN_EXPIRED",
			Message: "This sign-in link has expired",
		})
		return
	case err != nil:
		internalError(w, "consume magic link token", err)
		return
	}

	user, err := s.users.FindByID(r.Context(), userID)
	if errors.Is(err, model.ErrUserNotFound) || (err == nil && user.Status != model.StatusActive) {
		logMagicLinkUse("inactive_account", userID)
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{
			Error:   "INVALID_TOKEN",
			Message: "This sign-in link is invalid or has already been used",
		})
		return
	}
	if err != nil {
		internalError(w, "find user for magic link", err)
		return
	}

	resp, err := s.auth.issueSession(user, now, true)
	if err != nil {
		internalError(w, "issue session", err)
		return
	}

	logMagicLinkUse("success", user.ID)
	httpx.WriteJSON(w, http.StatusOK, resp)
}
