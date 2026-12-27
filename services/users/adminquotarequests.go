package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
)

type adminQuotaRequestsService struct {
	requests interface {
		ListAll(ctx context.Context, status string) ([]QuotaRequestWithUser, error)
		Decide(ctx context.Context, id, status, adminID string, now time.Time) (*QuotaRequest, error)
		Reopen(ctx context.Context, id string) error
	}
	users interface {
		SetQuota(ctx context.Context, id string, quotaBytes int64) error
	}
}

type quotaDecision struct {
	Status string `json:"status"`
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

func (s *adminQuotaRequestsService) decide(w http.ResponseWriter, r *http.Request) {
	var req quotaDecision
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyLen)).Decode(&req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_BODY", Message: "Request body must be valid JSON"})
		return
	}
	if req.Status != QuotaRequestApproved && req.Status != QuotaRequestRejected {
		httpx.WriteJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_STATUS", Message: "Status must be APPROVED or REJECTED"})
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
	defer cancel()

	now := time.Now().UTC()
	request, err := s.requests.Decide(ctx, r.PathValue("id"), req.Status, adminID(ctx), now)
	switch {
	case errors.Is(err, ErrQuotaRequestNotFound):
		httpx.WriteJSON(w, http.StatusNotFound, errorBody{Error: "QUOTA_REQUEST_NOT_FOUND", Message: "Quota request not found"})
		return
	case errors.Is(err, ErrQuotaRequestDecided):
		httpx.WriteJSON(w, http.StatusConflict, errorBody{Error: "QUOTA_REQUEST_DECIDED", Message: "This request has already been decided"})
		return
	case err != nil:
		internalError(w, "decide quota request", err)
		return
	}

	if request.Status == QuotaRequestApproved {
		if err := s.users.SetQuota(ctx, request.UserID, request.RequestedQuotaBytes); err != nil {
			s.reopen(ctx, request.ID)
			internalError(w, "set user quota", err)
			return
		}
	}

	log.Printf("event=quota_request_decided at=%s admin_id=%s request_id=%s user_id=%s status=%s quota_bytes=%d",
		now.Format(time.RFC3339), adminID(ctx), request.ID, request.UserID, request.Status, request.RequestedQuotaBytes)
	httpx.WriteJSON(w, http.StatusOK, request)
}

func (s *adminQuotaRequestsService) reopen(ctx context.Context, id string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.requests.Reopen(ctx, id); err != nil {
		log.Printf("event=quota_request_reopen_failed at=%s request_id=%s error=%q",
			time.Now().UTC().Format(time.RFC3339), id, err)
	}
}
