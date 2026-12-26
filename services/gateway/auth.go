package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
)

const sessionIssuer = "users-service"

var (
	errMissingToken = errors.New("missing token")
	errExpiredToken = errors.New("expired token")
	errInvalidToken = errors.New("invalid token")
)

type sessionClaims struct {
	Email string `json:"email"`
	jwt.RegisteredClaims
}

type sessionInfo struct {
	UserID string
	JTI    string
}

func authenticate(r *http.Request, secret []byte) (sessionInfo, error) {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	raw = strings.TrimSpace(raw)
	if !ok || raw == "" {
		return sessionInfo{}, errMissingToken
	}

	var claims sessionClaims
	_, err := jwt.ParseWithClaims(raw, &claims,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(sessionIssuer),
		jwt.WithExpirationRequired(),
	)
	if errors.Is(err, jwt.ErrTokenExpired) {
		return sessionInfo{}, errExpiredToken
	}
	if err != nil || claims.Subject == "" || claims.ID == "" {
		return sessionInfo{}, errInvalidToken
	}
	return sessionInfo{UserID: claims.Subject, JTI: claims.ID}, nil
}

type sessionChecker struct {
	baseURL string
	client  *http.Client
}

func newSessionChecker(usersURL string, timeout time.Duration) *sessionChecker {
	return &sessionChecker{
		baseURL: strings.TrimRight(usersURL, "/"),
		client:  &http.Client{Timeout: timeout},
	}
}

func (c *sessionChecker) IsRevoked(ctx context.Context, jti string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.baseURL+"/internal/sessions/"+url.PathEscape(jti), nil)
	if err != nil {
		return false, err
	}
	res, err := c.client.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("users service answered %d", res.StatusCode)
	}
	var body struct {
		Revoked bool `json:"revoked"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<10)).Decode(&body); err != nil {
		return false, err
	}
	return body.Revoked, nil
}

func stripIdentity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("X-User-Id")
		next.ServeHTTP(w, r)
	})
}

func logRejected(r *http.Request, reason string) {
	log.Printf("event=request_rejected at=%s reason=%s method=%s path=%s",
		time.Now().UTC().Format(time.RFC3339), reason, r.Method, r.URL.Path)
}

func requireAuth(secret []byte, checker *sessionChecker, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := authenticate(r, secret)
		if err != nil {
			switch {
			case errors.Is(err, errMissingToken):
				logRejected(r, "missing_token")
			case errors.Is(err, errExpiredToken):
				logRejected(r, "expired_token")
			default:
				logRejected(r, "invalid_token")
			}
			httpx.WriteJSON(w, http.StatusUnauthorized, errorBody{
				Error:   "UNAUTHENTICATED",
				Message: "Authentication required. Please sign in to continue.",
			})
			return
		}

		revoked, err := checker.IsRevoked(r.Context(), session.JTI)
		if err != nil {
			logRejected(r, "session_check_unavailable")
			httpx.WriteJSON(w, http.StatusServiceUnavailable, errorBody{
				Error:   "SERVICE_UNAVAILABLE",
				Message: "The requested service is currently unavailable",
			})
			return
		}
		if revoked {
			logRejected(r, "revoked_token")
			httpx.WriteJSON(w, http.StatusUnauthorized, errorBody{
				Error:   "UNAUTHENTICATED",
				Message: "Authentication required. Please sign in to continue.",
			})
			return
		}

		r.Header.Set("X-User-Id", session.UserID)
		next.ServeHTTP(w, r)
	})
}
