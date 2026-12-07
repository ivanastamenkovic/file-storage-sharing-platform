package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

const magicLinkGenericMessage = "If an account with this email exists, we sent a sign-in link."

type magicLinkService struct {
	users      *userStore
	tokens     *authTokenStore
	mailer     *smtpMailer
	appBaseURL string
	tokenTTL   time.Duration
	cooldown   time.Duration
}

type magicLinkRequest struct {
	Email string `json:"email"`
}

func (s *magicLinkService) request(w http.ResponseWriter, r *http.Request) {
	var req magicLinkRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "Request body must be valid JSON"})
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	addr, err := mail.ParseAddress(email)
	if email == "" || err != nil || addr.Address != email || len(email) > maxEmailLen {
		writeJSON(w, http.StatusBadRequest, validationErrorBody{
			Error:   "VALIDATION_ERROR",
			Message: "Some fields are invalid",
			Fields:  map[string]string{"email": "Email is not valid"},
		})
		return
	}

	go s.process(email)

	writeJSON(w, http.StatusOK, map[string]string{"message": magicLinkGenericMessage})
}

func logMagicLinkRequest(tokenCreated bool, reason string) {
	log.Printf("event=magic_link_request at=%s token_created=%t reason=%s",
		time.Now().UTC().Format(time.RFC3339), tokenCreated, reason)
}

func (s *magicLinkService) process(email string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	user, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		logMagicLinkRequest(false, "unknown_account")
		return
	}
	if err != nil {
		log.Printf("magic link: find user: %v", err)
		logMagicLinkRequest(false, "lookup_error")
		return
	}
	if user.Status != StatusActive {
		logMagicLinkRequest(false, "inactive_account")
		return
	}

	now := time.Now().UTC()
	if s.cooldown > 0 {
		recent, err := s.tokens.CreatedSince(ctx, user.ID, TokenMagicLink, now.Add(-s.cooldown))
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

	if err := s.tokens.InvalidateUnused(ctx, user.ID, TokenMagicLink); err != nil {
		log.Printf("magic link: invalidate old tokens for user %s: %v", user.ID, err)
		logMagicLinkRequest(false, "invalidate_error")
		return
	}

	token, tokenHash, err := newToken()
	if err != nil {
		log.Printf("magic link: generate token: %v", err)
		logMagicLinkRequest(false, "token_error")
		return
	}
	if err := s.tokens.Create(ctx, &authToken{
		TokenHash: tokenHash,
		UserID:    user.ID,
		Type:      TokenMagicLink,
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