package main

import (
	"context"
	"net/http"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
)

type adminQuotaRequestsService struct {
	requests interface {
		ListAll(ctx context.Context, status string) ([]QuotaRequestWithUser, error)
	}
}

func (s *adminQuotaRequestsService) list(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	switch status {
	case "", QuotaRequestPending, QuotaRequestApproved, QuotaRequestRejected:
	default:
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{
			Error:   "INVALID_STATUS",
			Message: "Status must be PENDING, APPROVED or REJECTED",
		})
		return
	}

	requests, err := s.requests.ListAll(r.Context(), status)
	if err != nil {
		internalError(w, "list all quota requests", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]QuotaRequestWithUser{"requests": requests})
}
