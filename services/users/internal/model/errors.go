package model

import "errors"

var (
	ErrEmailTaken   = errors.New("email already registered")
	ErrUserNotFound = errors.New("user not found")
	ErrInvalidToken = errors.New("invalid confirmation token")
	ErrTokenExpired = errors.New("confirmation token expired")

	ErrOTPInvalid        = errors.New("invalid or already used code")
	ErrOTPExpired        = errors.New("code expired")
	ErrOTPTooManyAttempt = errors.New("too many attempts")

	ErrAuthTokenInvalid = errors.New("invalid or already used token")
	ErrAuthTokenExpired = errors.New("token expired")

	ErrQuotaRequestPending  = errors.New("user already has a pending quota request")
	ErrQuotaRequestNotFound = errors.New("quota request not found")
	ErrQuotaRequestDecided  = errors.New("quota request has already been decided")
)
