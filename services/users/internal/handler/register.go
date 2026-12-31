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

type registrationService struct {
	store        *repository.UserStore
	mailer       *mail.SMTPMailer
	appBaseURL   string
	defaultQuota int64
	tokenTTL     time.Duration
	adminEmail   string
}

type registerRequest struct {
	FirstName       string `json:"firstName"`
	LastName        string `json:"lastName"`
	Email           string `json:"email"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirmPassword"`
}

type registerResponse struct {
	ID                string `json:"id"`
	Email             string `json:"email"`
	Status            string `json:"status"`
	StorageQuotaBytes int64  `json:"storageQuotaBytes"`
	Message           string `json:"message"`
}

type confirmRequest struct {
	Token string `json:"token"`
}

func validateRegistration(req *registerRequest) map[string]string {
	fields := map[string]string{}

	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	if msg := model.NameProblem(req.FirstName, "First name"); msg != "" {
		fields["firstName"] = msg
	}
	if msg := model.NameProblem(req.LastName, "Last name"); msg != "" {
		fields["lastName"] = msg
	}
	if msg := model.EmailProblem(req.Email); msg != "" {
		fields["email"] = msg
	}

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

	return fields
}

func (s *registrationService) register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen))
	if err := dec.Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "Request body must be valid JSON"})
		return
	}

	if fields := validateRegistration(&req); len(fields) > 0 {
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
	id, err := model.NewID()
	if err != nil {
		internalError(w, "generate id", err)
		return
	}
	token, tokenHash, err := model.NewToken()
	if err != nil {
		internalError(w, "generate token", err)
		return
	}

	now := time.Now().UTC()
	user := &model.User{
		ID:                id,
		FirstName:         req.FirstName,
		LastName:          req.LastName,
		Email:             req.Email,
		PasswordHash:      string(passwordHash),
		Status:            model.StatusPending,
		StorageQuotaBytes: s.defaultQuota,
		Role:              model.RoleUser,
		CreatedAt:         now,
		PasswordChangedAt: now,
		Confirmation:      &model.Confirmation{TokenHash: tokenHash, ExpiresAt: now.Add(s.tokenTTL)},
	}

	if err := s.store.Create(r.Context(), user); err != nil {
		if errors.Is(err, model.ErrEmailTaken) {
			httpx.WriteJSON(w, http.StatusConflict, validationErrorBody{
				Error:   "EMAIL_TAKEN",
				Message: "An account with this email already exists",
				Fields:  map[string]string{"email": "An account with this email already exists"},
			})
			return
		}
		internalError(w, "create user", err)
		return
	}

	link := s.appBaseURL + "/confirm?token=" + token
	if err := s.mailer.SendConfirmation(user.Email, user.FirstName, link, s.tokenTTL); err != nil {
		log.Printf("send confirmation to user %s: %v", user.ID, err)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if delErr := s.store.Delete(ctx, user.ID); delErr != nil {
			log.Printf("rollback user %s: %v", user.ID, delErr)
		}
		httpx.WriteJSON(w, http.StatusBadGateway, errorBody{
			Error:   "EMAIL_DELIVERY_FAILED",
			Message: "We could not send the confirmation email, please try again later",
		})
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, registerResponse{
		ID:                user.ID,
		Email:             user.Email,
		Status:            user.Status,
		StorageQuotaBytes: user.StorageQuotaBytes,
		Message:           "Registration successful. Check your email to confirm your account.",
	})
}

func (s *registrationService) confirm(w http.ResponseWriter, r *http.Request) {
	var req confirmRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen))
	if err := dec.Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "A confirmation token is required"})
		return
	}

	err := s.store.Activate(r.Context(), model.HashToken(strings.TrimSpace(req.Token)), time.Now().UTC())
	switch {
	case errors.Is(err, model.ErrInvalidToken):
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{
			Error:   "INVALID_TOKEN",
			Message: "This confirmation link is invalid or has already been used",
		})
	case errors.Is(err, model.ErrTokenExpired):
		httpx.WriteJSON(w, http.StatusGone, errorBody{
			Error:   "TOKEN_EXPIRED",
			Message: "This confirmation link has expired",
		})
	case err != nil:
		internalError(w, "activate user", err)
	default:
		if err := EnsureAdmin(r.Context(), s.store, s.adminEmail); err != nil {
			log.Printf("grant admin role: %v", err)
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{
			"status":  model.StatusActive,
			"message": "Your account is confirmed. You can now sign in.",
		})
	}
}
