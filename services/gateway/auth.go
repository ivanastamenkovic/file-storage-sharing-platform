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
	"strconv"
	"strings"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/auth"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
)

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

func (c *sessionChecker) IsRevoked(ctx context.Context, session auth.Session) (bool, error) {
	query := url.Values{
		"userId":   {session.UserID},
		"issuedAt": {strconv.FormatInt(session.IssuedAt.Unix(), 10)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.baseURL+"/internal/sessions/"+url.PathEscape(session.JTI)+"?"+query.Encode(), nil)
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
		Revoked *bool `json:"revoked"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<10)).Decode(&body); err != nil {
		return false, err
	}
	if body.Revoked == nil {
		return false, errors.New("users service answer has no revoked field")
	}
	return *body.Revoked, nil
}

func stripIdentity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("X-User-Id")
		next.ServeHTTP(w, r)
	})
}

func logRejected(r *http.Request, reason string) {
	log.Printf("event=request_rejected at=%s reason=%s method=%s path=%q",
		time.Now().UTC().Format(time.RFC3339), reason, r.Method, r.URL.Path)
}

func requireAuth(secret []byte, checker *sessionChecker, limiter *rateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := auth.Authenticate(r, secret)
		if err != nil {
			if !limiter.accept(w, r, ipKey(r)) {
				return
			}
			switch {
			case errors.Is(err, auth.ErrMissingToken):
				logRejected(r, "missing_token")
			case errors.Is(err, auth.ErrExpiredToken):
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

		if !limiter.accept(w, r, "user:"+session.UserID) {
			return
		}
		revoked, err := checker.IsRevoked(r.Context(), session)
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
