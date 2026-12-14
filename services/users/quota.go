package main

import (
	"context"
	"errors"
	"net/http"
)

type quotaService struct {
	users interface {
		FindByID(ctx context.Context, id string) (*User, error)
	}
}

// get returns the storage quota of one user. It is an internal endpoint
// used by other services and is not exposed through the gateway.
func (s *quotaService) get(w http.ResponseWriter, r *http.Request) {
	user, err := s.users.FindByID(r.Context(), r.PathValue("id"))
	if errors.Is(err, ErrUserNotFound) {
		writeJSON(w, http.StatusNotFound, errorBody{
			Error:   "USER_NOT_FOUND",
			Message: "User not found",
		})
		return
	}
	if err != nil {
		internalError(w, "load user quota", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]int64{"storageQuotaBytes": user.StorageQuotaBytes})
}
