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

type sessionStatus struct {
	Revoked         *bool `json:"revoked"`
	PasswordExpired *bool `json:"passwordExpired"`
}

func (c *sessionChecker) Check(ctx context.Context, session auth.Session) (sessionStatus, error) {
	query := url.Values{
		"userId":    {session.UserID},
		"issuedAt":  {strconv.FormatInt(session.IssuedAt.Unix(), 10)},
		"magicLink": {strconv.FormatBool(session.MagicLink)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.baseURL+"/internal/sessions/"+url.PathEscape(session.JTI)+"?"+query.Encode(), nil)
	if err != nil {
		return sessionStatus{}, err
	}
	res, err := c.client.Do(req)
	if err != nil {
		return sessionStatus{}, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return sessionStatus{}, fmt.Errorf("users service answered %d", res.StatusCode)
	}
	var status sessionStatus
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<10)).Decode(&status); err != nil {
		return sessionStatus{}, err
	}
	if status.Revoked == nil || status.PasswordExpired == nil {
		return sessionStatus{}, errors.New("users service answer is not complete")
	}
	return status, nil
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
		status, err := checker.Check(r.Context(), session)
		if err != nil {
			logRejected(r, "session_check_unavailable")
			httpx.WriteJSON(w, http.StatusServiceUnavailable, errorBody{
				Error:   "SERVICE_UNAVAILABLE",
				Message: "The requested service is currently unavailable",
			})
			return
		}
		if *status.Revoked {
			logRejected(r, "revoked_token")
			httpx.WriteJSON(w, http.StatusUnauthorized, errorBody{
				Error:   "UNAUTHENTICATED",
				Message: "Authentication required. Please sign in to continue.",
			})
			return
		}

		if *status.PasswordExpired {
			logRejected(r, "password_expired")
			httpx.WriteJSON(w, http.StatusForbidden, errorBody{
				Error:   "PASSWORD_CHANGE_REQUIRED",
				Message: "Your password has expired, please change it to continue",
			})
			return
		}

		r.Header.Set("X-User-Id", session.UserID)
		next.ServeHTTP(w, r)
	})
}
