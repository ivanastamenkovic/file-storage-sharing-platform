package handler

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

type adminUsersService struct {
	users interface {
		List(ctx context.Context) ([]model.User, error)
	}
	usage interface {
		UsageByUser(ctx context.Context) (map[string]int64, error)
	}
}

type adminUserView struct {
	ID         string `json:"id"`
	FirstName  string `json:"firstName"`
	LastName   string `json:"lastName"`
	Email      string `json:"email"`
	QuotaBytes int64  `json:"quotaBytes"`
	UsedBytes  *int64 `json:"usedBytes"`
}

func (s *adminUsersService) list(w http.ResponseWriter, r *http.Request) {
	users, err := s.users.List(r.Context())
	if err != nil {
		internalError(w, "list users", err)
		return
	}
	usage, usageErr := s.usage.UsageByUser(r.Context())
	if usageErr != nil {
		log.Printf("event=usage_fetch_failed at=%s error=%q", time.Now().UTC().Format(time.RFC3339), usageErr)
	}

	views := make([]adminUserView, 0, len(users))
	for _, user := range users {
		view := adminUserView{
			ID:         user.ID,
			FirstName:  user.FirstName,
			LastName:   user.LastName,
			Email:      user.Email,
			QuotaBytes: user.StorageQuotaBytes,
		}
		if usageErr == nil {
			used := usage[user.ID]
			view.UsedBytes = &used
		}
		views = append(views, view)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]adminUserView{"users": views})
}
