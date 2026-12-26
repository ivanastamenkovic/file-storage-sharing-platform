package users

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/model"
)

func TestQuotaBytesReturnsQuota(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`{"storageQuotaBytes": 5368709120}`))
	}))
	defer srv.Close()

	quota, err := NewQuotaClient(srv.URL+"/", time.Second).QuotaBytes(context.Background(), "user-1")

	if err != nil || quota != 5368709120 {
		t.Fatalf("got %d, %v; want 5368709120", quota, err)
	}
	if path != "/internal/users/user-1/quota" {
		t.Errorf("unexpected path %q", path)
	}
}

func TestQuotaBytesFailsWhenAnswerIsNotUsable(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{"unknown user", http.StatusNotFound, `{"error":"USER_NOT_FOUND"}`},
		{"server error", http.StatusInternalServerError, `{}`},
		{"missing field", http.StatusOK, `{}`},
		{"not json", http.StatusOK, `oops`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			_, err := NewQuotaClient(srv.URL, time.Second).QuotaBytes(context.Background(), "user-1")
			if !errors.Is(err, model.ErrQuotaUnavailable) {
				t.Fatalf("got %v, want ErrQuotaUnavailable", err)
			}
		})
	}
}

func TestQuotaBytesFailsWhenServiceIsDownOrSlow(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	if _, err := NewQuotaClient(down.URL, time.Second).QuotaBytes(context.Background(), "user-1"); !errors.Is(err, model.ErrQuotaUnavailable) {
		t.Errorf("service down: got %v, want ErrQuotaUnavailable", err)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer slow.Close()
	if _, err := NewQuotaClient(slow.URL, 20*time.Millisecond).QuotaBytes(context.Background(), "user-1"); !errors.Is(err, model.ErrQuotaUnavailable) {
		t.Errorf("service slow: got %v, want ErrQuotaUnavailable", err)
	}
}
