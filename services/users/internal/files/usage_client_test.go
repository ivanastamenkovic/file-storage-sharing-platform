package files

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestUsageClientRejectsBadAnswers(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{"valid", http.StatusOK, `{"usage":[{"userId":"u1","usedBytes":42}]}`, false},
		{"nobody has files", http.StatusOK, `{"usage":[]}`, false},
		{"missing field", http.StatusOK, `{}`, true},
		{"not json", http.StatusOK, `oops`, true},
		{"error status", http.StatusInternalServerError, `{"usage":[]}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			_, err := NewUsageClient(server.URL, time.Second).UsageByUser(context.Background())
			if (err != nil) != tt.wantErr {
				t.Errorf("got error %v, want error: %v", err, tt.wantErr)
			}
		})
	}
}
