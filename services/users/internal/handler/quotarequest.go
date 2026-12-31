package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

type quotaRequestService struct {
	requests interface {
		Create(ctx context.Context, request *model.QuotaRequest) error
		ListByUser(ctx context.Context, userID string) ([]model.QuotaRequest, error)
	}
	currentUser func(w http.ResponseWriter, r *http.Request) (*model.User, bool)
	maxQuota    int64
}

type createQuotaRequest struct {
	QuotaBytes int64 `json:"quotaBytes"`
}

func (s *quotaRequestService) validate(requested, current int64) string {
	if requested <= current {
		return "Requested quota must be higher than your current quota"
	}
	if requested > s.maxQuota {
		return "Requested quota is higher than the maximum allowed quota"
	}
	return ""
}

func (s *quotaRequestService) create(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(w, r)
	if !ok {
		return
	}

	var req createQuotaRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen)).Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "Requested quota must be a whole number of bytes"})
		return
	}
	if msg := s.validate(req.QuotaBytes, user.StorageQuotaBytes); msg != "" {
		httpx.WriteJSON(w, http.StatusBadRequest, validationErrorBody{
			Error:   "VALIDATION_ERROR",
			Message: msg,
			Fields:  map[string]string{"quotaBytes": msg},
		})
		return
	}

	id, err := model.NewID()
	if err != nil {
		internalError(w, "generate quota request id", err)
		return
	}
	request := &model.QuotaRequest{
		ID:                  id,
		UserID:              user.ID,
		CurrentQuotaBytes:   user.StorageQuotaBytes,
		RequestedQuotaBytes: req.QuotaBytes,
		Status:              model.QuotaRequestPending,
		CreatedAt:           time.Now().UTC(),
	}
	err = s.requests.Create(r.Context(), request)
	if errors.Is(err, model.ErrQuotaRequestPending) {
		httpx.WriteJSON(w, http.StatusConflict, errorBody{
			Error:   "QUOTA_REQUEST_PENDING",
			Message: "You already have a request waiting for a decision",
		})
		return
	}
	if err != nil {
		internalError(w, "create quota request", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, request)
}

func (s *quotaRequestService) list(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	requests, err := s.requests.ListByUser(r.Context(), user.ID)
	if err != nil {
		internalError(w, "list quota requests", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"quotaBytes":    user.StorageQuotaBytes,
		"maxQuotaBytes": s.maxQuota,
		"requests":      requests,
	})
}
