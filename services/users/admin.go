package main

import (
	"context"
	"errors"
	"log"
	"net/mail"
	"strings"
	"time"
)

func parseAdminEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	if email == "" {
		return "", nil
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "", errors.New("must be a valid email address")
	}
	return email, nil
}

func ensureAdmin(ctx context.Context, users *userStore, email string) error {
	if email == "" {
		return nil
	}
	userID, err := users.GrantAdmin(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	log.Printf("event=admin_role_granted at=%s user_id=%s", time.Now().UTC().Format(time.RFC3339), userID)
	return nil
}
