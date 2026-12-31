package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

type fakePasswordAttempts struct {
	attempt model.PasswordAttempt
	err     error
}

func (f *fakePasswordAttempts) Take(ctx context.Context, email string, now time.Time) (model.PasswordAttempt, error) {
	return f.attempt, f.err
}

func (f *fakePasswordAttempts) Reset(ctx context.Context, email string) error {
	return nil
}

func sendLogin(attempts passwordAttemptLimiter) *httptest.ResponseRecorder {
	svc := &loginService{attempts: attempts}
	rec := httptest.NewRecorder()
	body := strings.NewReader(`{"email":"ana@test.com","password":"Test-Password1"}`)
	svc.login(rec, httptest.NewRequest(http.MethodPost, "/login", body))
	return rec
}

func TestLoginIsRejectedWhileLocked(t *testing.T) {
	rec := sendLogin(&fakePasswordAttempts{
		attempt: model.PasswordAttempt{Blocked: true, Until: time.Now().Add(time.Minute)},
	})

	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "PASSWORD_LOCKED") {
		t.Errorf("got %d %s, want 429 PASSWORD_LOCKED", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Retry-After"); got != "60" {
		t.Errorf("got Retry-After %q, want 60", got)
	}
}

func TestLoginIsRejectedWhenAttemptsCannotBeCounted(t *testing.T) {
	rec := sendLogin(&fakePasswordAttempts{err: errors.New("database is down")})

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("got %d, want 500", rec.Code)
	}
}
