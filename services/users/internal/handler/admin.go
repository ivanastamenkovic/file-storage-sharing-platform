package handler

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/repository"
)

type adminIDKey struct{}

func adminID(ctx context.Context) string {
	id, _ := ctx.Value(adminIDKey{}).(string)
	return id
}

type adminGuard struct {
	currentUser func(w http.ResponseWriter, r *http.Request) (*model.User, bool)
}

func (g *adminGuard) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := g.currentUser(w, r)
		if !ok {
			return
		}
		if user.EffectiveRole() != model.RoleAdmin {
			log.Printf("event=access_denied reason=not_admin at=%s user_id=%s method=%s path=%q",
				time.Now().UTC().Format(time.RFC3339), user.ID, r.Method, r.URL.Path)
			httpx.WriteJSON(w, http.StatusForbidden, errorBody{
				Error:   "FORBIDDEN",
				Message: "You do not have permission to perform this action",
			})
			return
		}
		log.Printf("event=admin_activity at=%s user_id=%s method=%s path=%q",
			time.Now().UTC().Format(time.RFC3339), user.ID, r.Method, r.URL.Path)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), adminIDKey{}, user.ID)))
	})
}

func ParseAdminEmail(value string) (string, error) {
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

func EnsureAdmin(ctx context.Context, users *repository.UserStore, email string) error {
	if email == "" {
		return nil
	}
	userID, err := users.GrantAdmin(ctx, email)
	if errors.Is(err, model.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	log.Printf("event=admin_role_granted at=%s user_id=%s", time.Now().UTC().Format(time.RFC3339), userID)
	return nil
}
