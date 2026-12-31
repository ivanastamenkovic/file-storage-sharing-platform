package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/config"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"golang.org/x/crypto/bcrypt"
)

type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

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

	adminEmail, err := parseAdminEmail(os.Getenv("ADMIN_EMAIL"))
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

	client := connectMongo(config.Getenv("MONGO_URI", "mongodb://localhost:27017"))
	defer func() { _ = client.Disconnect(context.Background()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	db := client.Database(config.Getenv("MONGO_DB", "users"))
	store, err := newUserStore(ctx, db)
	if err != nil {
		log.Fatalf("could not prepare users collection: %v", err)
	}
	if err := ensureAdmin(ctx, store, adminEmail); err != nil {
		log.Fatalf("could not prepare administrator: %v", err)
	}

	challenges, err := newChallengeStore(ctx, db)
	cancel()
	if err != nil {
		log.Fatalf("could not prepare login challenges collection: %v", err)
	}

	tokenCtx, tokenCancel := context.WithTimeout(context.Background(), 15*time.Second)
	authTokens, err := newAuthTokenStore(tokenCtx, db)
	tokenCancel()
	if err != nil {
		log.Fatalf("could not prepare auth tokens collection: %v", err)
	}

	revokedCtx, revokedCancel := context.WithTimeout(context.Background(), 15*time.Second)
	revokedTokens, err := newRevokedTokenStore(revokedCtx, db)
	revokedCancel()
	if err != nil {
		log.Fatalf("could not prepare revoked tokens collection: %v", err)
	}

	attemptsCtx, attemptsCancel := context.WithTimeout(context.Background(), 15*time.Second)
	passwordAttempts, err := newPasswordAttemptStore(attemptsCtx, db, passwordMaxAttempts, passwordAttemptsLockout)
	attemptsCancel()
	if err != nil {
		log.Fatalf("could not prepare password attempts collection: %v", err)
	}

	quotaCtx, quotaCancel := context.WithTimeout(context.Background(), 15*time.Second)
	quotaRequests, err := newQuotaRequestStore(quotaCtx, db)
	quotaCancel()
	if err != nil {
		log.Fatalf("could not prepare quota requests collection: %v", err)
	}

	mailer := newSMTPMailer(
		config.Getenv("SMTP_HOST", "localhost"),
		config.Getenv("SMTP_PORT", "1025"),
		config.Getenv("SMTP_FROM", "no-reply@filestorage.local"),
		os.Getenv("SMTP_USERNAME"),
		os.Getenv("SMTP_PASSWORD"),
	)
	appBaseURL := strings.TrimRight(config.Getenv("APP_BASE_URL", "https://localhost:5173"), "/")

	svc := &registrationService{
		store:        store,
		mailer:       mailer,
		appBaseURL:   appBaseURL,
		defaultQuota: quota,
		tokenTTL:     tokenTTL,
		adminEmail:   adminEmail,
	}

	auth := &loginService{
		users:                  store,
		challenges:             challenges,
		attempts:               passwordAttempts,
		mailer:                 mailer,
		otpTTL:                 otpTTL,
		otpMaxAttempts:         otpMaxAttempts,
		jwtSecret:              []byte(jwtSecret),
		sessionTTL:             sessionTTL,
		passwordMaxAge:         passwordMaxAge,
		passwordExpiredLockout: passwordExpiredLockout,
		dummyHash:              dummyHash,
	}

	resetSvc := &passwordResetService{
		users:      store,
		tokens:     authTokens,
		attempts:   passwordAttempts,
		mailer:     mailer,
		appBaseURL: appBaseURL,
		tokenTTL:   passwordResetTTL,
		cooldown:   authEmailCooldown,
	}

	changeSvc := &passwordChangeService{
		users:     store,
		revoked:   revokedTokens,
		auth:      auth,
		attempts:  passwordAttempts,
		jwtSecret: []byte(jwtSecret),
		minAge:    passwordMinAge,
		maxAge:    passwordMaxAge,
	}

	magicSvc := &magicLinkService{
		users:      store,
		tokens:     authTokens,
		mailer:     mailer,
		auth:       auth,
		appBaseURL: appBaseURL,
		tokenTTL:   magicLinkTTL,
		cooldown:   authEmailCooldown,
	}

	logoutSvc := &logoutService{
		revoked:   revokedTokens,
		jwtSecret: []byte(jwtSecret),
	}

	sessionCheckSvc := &sessionCheckService{
		revoked: revokedTokens,
		users:   store,
		maxAge:  passwordMaxAge,
	}

	quotaSvc := &quotaService{users: store}

	quotaRequestSvc := &quotaRequestService{
		requests:    quotaRequests,
		currentUser: changeSvc.currentUser,
		maxQuota:    maxQuota,
	}

	guard := &adminGuard{currentUser: changeSvc.currentUser}
	adminMux := http.NewServeMux()

	adminUsersSvc := &adminUsersService{
		users: store,
		usage: newUsageClient(config.Getenv("FILES_SERVICE_URL", "http://localhost:8082"), usageTimeout),
	}

	adminMux.HandleFunc("GET /admin/users", adminUsersSvc.list)
	adminQuotaRequestsSvc := &adminQuotaRequestsService{requests: quotaRequests, users: store}
	adminMux.HandleFunc("GET /admin/quota-requests", adminQuotaRequestsSvc.list)
	adminMux.HandleFunc("POST /admin/quota-requests/{id}/decision", adminQuotaRequestsSvc.decide)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "users"})
	})
	mux.HandleFunc("POST /register", svc.register)
	mux.HandleFunc("POST /confirm", svc.confirm)
	mux.HandleFunc("POST /login", auth.login)
	mux.HandleFunc("POST /login/verify", auth.verify)
	mux.HandleFunc("POST /password-reset/request", resetSvc.request)
	mux.HandleFunc("POST /password-reset/confirm", resetSvc.confirm)
	mux.HandleFunc("GET /password/status", changeSvc.getStatus)
	mux.HandleFunc("POST /password/change", changeSvc.change)
	mux.HandleFunc("POST /magic-link/request", magicSvc.request)
	mux.HandleFunc("POST /magic-link/verify", magicSvc.verify)
	mux.HandleFunc("POST /logout", logoutSvc.logout)
	mux.HandleFunc("POST /quota-requests", quotaRequestSvc.create)
	mux.HandleFunc("GET /quota-requests", quotaRequestSvc.list)
	mux.HandleFunc("GET /internal/sessions/{jti}", sessionCheckSvc.check)
	mux.HandleFunc("GET /internal/users/{id}/quota", quotaSvc.get)
	mux.Handle("/admin/", guard.protect(adminMux))

	log.Printf("users service listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, httpx.LogInvalidInput(mux)))
}
