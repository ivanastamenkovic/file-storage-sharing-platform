package handler

import (
	"context"
	"log"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

type passwordAttemptLimiter interface {
	Take(ctx context.Context, email string, now time.Time) (model.PasswordAttempt, error)
	Reset(ctx context.Context, email string) error
}

func writePasswordLocked(w http.ResponseWriter, until, now time.Time) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(until.Sub(now).Seconds()))))
	httpx.WriteJSON(w, http.StatusTooManyRequests, errorBody{
		Error:   "PASSWORD_LOCKED",
		Message: "Too many wrong passwords. Try again later, reset your password or use a magic link.",
	})
}

func logPasswordLocked(userID string, until time.Time) {
	log.Printf("event=password_locked at=%s user_id=%q blocked_until=%s",
		time.Now().UTC().Format(time.RFC3339), userID, until.UTC().Format(time.RFC3339))
}
