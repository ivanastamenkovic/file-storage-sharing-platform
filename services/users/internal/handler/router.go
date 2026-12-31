package handler

import (
	"net/http"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/files"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/mail"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/repository"
)

type Dependencies struct {
	Users            *repository.UserStore
	Challenges       *repository.ChallengeStore
	AuthTokens       *repository.AuthTokenStore
	RevokedTokens    *repository.RevokedTokenStore
	PasswordAttempts *repository.PasswordAttemptStore
	QuotaRequests    *repository.QuotaRequestStore
	Mailer           *mail.SMTPMailer
	Usage            *files.UsageClient
}

type Config struct {
	AppBaseURL             string
	AdminEmail             string
	JWTSecret              []byte
	DummyHash              []byte
	DefaultQuota           int64
	MaxQuota               int64
	OTPMaxAttempts         int
	OTPTTL                 time.Duration
	SessionTTL             time.Duration
	ConfirmationTTL        time.Duration
	PasswordResetTTL       time.Duration
	MagicLinkTTL           time.Duration
	AuthEmailCooldown      time.Duration
	PasswordMinAge         time.Duration
	PasswordMaxAge         time.Duration
	PasswordExpiredLockout time.Duration
}

func NewRouter(deps Dependencies, cfg Config) http.Handler {
	svc := &registrationService{
		store:        deps.Users,
		mailer:       deps.Mailer,
		appBaseURL:   cfg.AppBaseURL,
		defaultQuota: cfg.DefaultQuota,
		tokenTTL:     cfg.ConfirmationTTL,
		adminEmail:   cfg.AdminEmail,
	}

	auth := &loginService{
		users:                  deps.Users,
		challenges:             deps.Challenges,
		attempts:               deps.PasswordAttempts,
		mailer:                 deps.Mailer,
		otpTTL:                 cfg.OTPTTL,
		otpMaxAttempts:         cfg.OTPMaxAttempts,
		jwtSecret:              cfg.JWTSecret,
		sessionTTL:             cfg.SessionTTL,
		passwordMaxAge:         cfg.PasswordMaxAge,
		passwordExpiredLockout: cfg.PasswordExpiredLockout,
		dummyHash:              cfg.DummyHash,
	}

	resetSvc := &passwordResetService{
		users:      deps.Users,
		tokens:     deps.AuthTokens,
		attempts:   deps.PasswordAttempts,
		mailer:     deps.Mailer,
		appBaseURL: cfg.AppBaseURL,
		tokenTTL:   cfg.PasswordResetTTL,
		cooldown:   cfg.AuthEmailCooldown,
	}

	changeSvc := &passwordChangeService{
		users:     deps.Users,
		revoked:   deps.RevokedTokens,
		auth:      auth,
		attempts:  deps.PasswordAttempts,
		jwtSecret: cfg.JWTSecret,
		minAge:    cfg.PasswordMinAge,
		maxAge:    cfg.PasswordMaxAge,
	}

	magicSvc := &magicLinkService{
		users:      deps.Users,
		tokens:     deps.AuthTokens,
		mailer:     deps.Mailer,
		auth:       auth,
		appBaseURL: cfg.AppBaseURL,
		tokenTTL:   cfg.MagicLinkTTL,
		cooldown:   cfg.AuthEmailCooldown,
	}

	logoutSvc := &logoutService{
		revoked:   deps.RevokedTokens,
		jwtSecret: cfg.JWTSecret,
	}

	sessionCheckSvc := &sessionCheckService{
		revoked: deps.RevokedTokens,
		users:   deps.Users,
		maxAge:  cfg.PasswordMaxAge,
	}

	quotaSvc := &quotaService{users: deps.Users}

	quotaRequestSvc := &quotaRequestService{
		requests:    deps.QuotaRequests,
		currentUser: changeSvc.currentUser,
		maxQuota:    cfg.MaxQuota,
	}

	guard := &adminGuard{currentUser: changeSvc.currentUser}
	adminMux := http.NewServeMux()

	adminUsersSvc := &adminUsersService{
		users: deps.Users,
		usage: deps.Usage,
	}

	adminMux.HandleFunc("GET /admin/users", adminUsersSvc.list)
	adminQuotaRequestsSvc := &adminQuotaRequestsService{requests: deps.QuotaRequests, users: deps.Users}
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

	return httpx.LogInvalidInput(mux)
}
