package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/config"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/files"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/handler"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/mail"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/repository"
)

func main() {
	port := config.Getenv("PORT", "8081")

	quota, err := strconv.ParseInt(config.Getenv("DEFAULT_STORAGE_QUOTA_BYTES", "5368709120"), 10, 64)
	if err != nil || quota <= 0 {
		log.Fatalf("invalid DEFAULT_STORAGE_QUOTA_BYTES: %v", err)
	}
	maxQuota, err := strconv.ParseInt(config.Getenv("MAX_STORAGE_QUOTA_BYTES", "53687091200"), 10, 64)
	if err != nil || maxQuota < quota {
		log.Fatalf("invalid MAX_STORAGE_QUOTA_BYTES, it must be a number not lower than the default quota: %v", err)
	}

	tokenTTL, err := time.ParseDuration(config.Getenv("CONFIRMATION_TOKEN_TTL", "24h"))
	if err != nil || tokenTTL <= 0 {
		log.Fatalf("invalid CONFIRMATION_TOKEN_TTL: %v", err)
	}

	otpTTL, err := time.ParseDuration(config.Getenv("OTP_TTL", "5m"))
	if err != nil || otpTTL <= 0 {
		log.Fatalf("invalid OTP_TTL: %v", err)
	}
	otpMaxAttempts, err := strconv.Atoi(config.Getenv("OTP_MAX_ATTEMPTS", "5"))
	if err != nil || otpMaxAttempts <= 0 {
		log.Fatalf("invalid OTP_MAX_ATTEMPTS: %v", err)
	}

	sessionTTL, err := time.ParseDuration(config.Getenv("SESSION_TTL", "24h"))
	if err != nil || sessionTTL <= 0 {
		log.Fatalf("invalid SESSION_TTL: %v", err)
	}

	passwordResetTTL, err := time.ParseDuration(config.Getenv("PASSWORD_RESET_TOKEN_TTL", "15m"))
	if err != nil || passwordResetTTL <= 0 {
		log.Fatalf("invalid PASSWORD_RESET_TOKEN_TTL: %v", err)
	}

	magicLinkTTL, err := time.ParseDuration(config.Getenv("MAGIC_LINK_TTL", "10m"))
	if err != nil || magicLinkTTL <= 0 {
		log.Fatalf("invalid MAGIC_LINK_TTL: %v", err)
	}

	authEmailCooldown, err := time.ParseDuration(config.Getenv("AUTH_EMAIL_COOLDOWN", "60s"))
	if err != nil || authEmailCooldown < 0 {
		log.Fatalf("invalid AUTH_EMAIL_COOLDOWN: %v", err)
	}

	passwordMinAge, err := time.ParseDuration(config.Getenv("PASSWORD_MIN_AGE", "24h"))
	if err != nil || passwordMinAge < 0 {
		log.Fatalf("invalid PASSWORD_MIN_AGE: %v", err)
	}
	passwordMaxAge, err := time.ParseDuration(config.Getenv("PASSWORD_MAX_AGE", "1440h"))
	if err != nil || passwordMaxAge < 0 {
		log.Fatalf("invalid PASSWORD_MAX_AGE: %v", err)
	}
	if passwordMaxAge > 0 && passwordMaxAge <= passwordMinAge {
		log.Fatal("PASSWORD_MAX_AGE must be longer than PASSWORD_MIN_AGE")
	}

	passwordExpiredLockout, err := time.ParseDuration(config.Getenv("PASSWORD_EXPIRED_LOCKOUT", "24h"))
	if err != nil || passwordExpiredLockout < 0 {
		log.Fatalf("invalid PASSWORD_EXPIRED_LOCKOUT: %v", err)
	}

	passwordMaxAttempts, err := strconv.Atoi(config.Getenv("PASSWORD_MAX_ATTEMPTS", "5"))
	if err != nil || passwordMaxAttempts <= 0 {
		log.Fatalf("invalid PASSWORD_MAX_ATTEMPTS: %v", err)
	}
	passwordAttemptsLockout, err := time.ParseDuration(config.Getenv("PASSWORD_ATTEMPTS_LOCKOUT", "15m"))
	if err != nil || passwordAttemptsLockout <= 0 {
		log.Fatalf("invalid PASSWORD_ATTEMPTS_LOCKOUT: %v", err)
	}

	usageTimeout, err := time.ParseDuration(config.Getenv("USAGE_FETCH_TIMEOUT", "2s"))
	if err != nil || usageTimeout <= 0 {
		log.Fatalf("invalid USAGE_FETCH_TIMEOUT: %v", err)
	}

	adminEmail, err := handler.ParseAdminEmail(os.Getenv("ADMIN_EMAIL"))
	if err != nil {
		log.Fatalf("invalid ADMIN_EMAIL: %v", err)
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if len(jwtSecret) < 32 {
		log.Fatal("JWT_SECRET must be set and at least 32 characters long")
	}

	dummyHash, err := bcrypt.GenerateFromPassword([]byte("timing-equalizer"), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("could not prepare password hashing: %v", err)
	}

	client := repository.ConnectMongo(config.Getenv("MONGO_URI", "mongodb://localhost:27017"))
	defer func() { _ = client.Disconnect(context.Background()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	db := client.Database(config.Getenv("MONGO_DB", "users"))
	store, err := repository.NewUserStore(ctx, db)
	if err != nil {
		log.Fatalf("could not prepare users collection: %v", err)
	}
	if err := handler.EnsureAdmin(ctx, store, adminEmail); err != nil {
		log.Fatalf("could not prepare administrator: %v", err)
	}

	challenges, err := repository.NewChallengeStore(ctx, db)
	cancel()
	if err != nil {
		log.Fatalf("could not prepare login challenges collection: %v", err)
	}

	tokenCtx, tokenCancel := context.WithTimeout(context.Background(), 15*time.Second)
	authTokens, err := repository.NewAuthTokenStore(tokenCtx, db)
	tokenCancel()
	if err != nil {
		log.Fatalf("could not prepare auth tokens collection: %v", err)
	}

	revokedCtx, revokedCancel := context.WithTimeout(context.Background(), 15*time.Second)
	revokedTokens, err := repository.NewRevokedTokenStore(revokedCtx, db)
	revokedCancel()
	if err != nil {
		log.Fatalf("could not prepare revoked tokens collection: %v", err)
	}

	attemptsCtx, attemptsCancel := context.WithTimeout(context.Background(), 15*time.Second)
	passwordAttempts, err := repository.NewPasswordAttemptStore(attemptsCtx, db, passwordMaxAttempts, passwordAttemptsLockout)
	attemptsCancel()
	if err != nil {
		log.Fatalf("could not prepare password attempts collection: %v", err)
	}

	quotaCtx, quotaCancel := context.WithTimeout(context.Background(), 15*time.Second)
	quotaRequests, err := repository.NewQuotaRequestStore(quotaCtx, db)
	quotaCancel()
	if err != nil {
		log.Fatalf("could not prepare quota requests collection: %v", err)
	}

	mailer := mail.NewSMTPMailer(
		config.Getenv("SMTP_HOST", "localhost"),
		config.Getenv("SMTP_PORT", "1025"),
		config.Getenv("SMTP_FROM", "no-reply@filestorage.local"),
		os.Getenv("SMTP_USERNAME"),
		os.Getenv("SMTP_PASSWORD"),
	)
	appBaseURL := strings.TrimRight(config.Getenv("APP_BASE_URL", "https://localhost:5173"), "/")

	router := handler.NewRouter(handler.Dependencies{
		Users:            store,
		Challenges:       challenges,
		AuthTokens:       authTokens,
		RevokedTokens:    revokedTokens,
		PasswordAttempts: passwordAttempts,
		QuotaRequests:    quotaRequests,
		Mailer:           mailer,
		Usage:            files.NewUsageClient(config.Getenv("FILES_SERVICE_URL", "http://localhost:8082"), usageTimeout),
	}, handler.Config{
		AppBaseURL:             appBaseURL,
		AdminEmail:             adminEmail,
		JWTSecret:              []byte(jwtSecret),
		DummyHash:              dummyHash,
		DefaultQuota:           quota,
		MaxQuota:               maxQuota,
		OTPMaxAttempts:         otpMaxAttempts,
		OTPTTL:                 otpTTL,
		SessionTTL:             sessionTTL,
		ConfirmationTTL:        tokenTTL,
		PasswordResetTTL:       passwordResetTTL,
		MagicLinkTTL:           magicLinkTTL,
		AuthEmailCooldown:      authEmailCooldown,
		PasswordMinAge:         passwordMinAge,
		PasswordMaxAge:         passwordMaxAge,
		PasswordExpiredLockout: passwordExpiredLockout,
	})

	log.Printf("users service listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, router))
}
