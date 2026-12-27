package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeUserList []User

func (f fakeUserList) List(ctx context.Context) ([]User, error) {
	return f, nil
}

type fakeUsage struct {
	usage map[string]int64
	err   error
}

func (f fakeUsage) UsageByUser(ctx context.Context) (map[string]int64, error) {
	return f.usage, f.err
}

func listAdminUsers(t *testing.T, usage fakeUsage) (string, []adminUserView) {
	t.Helper()
	svc := &adminUsersService{
		users: fakeUserList{
			{ID: "u1", FirstName: "Ana", Email: "ana@test.com", PasswordHash: "secret-hash", StorageQuotaBytes: 100},
			{ID: "u2", FirstName: "Marko", Email: "marko@test.com", Confirmation: &confirmation{TokenHash: "secret-token"}, StorageQuotaBytes: 200},
		},
		usage: usage,
	}
	rec := httptest.NewRecorder()
	svc.list(rec, httptest.NewRequest(http.MethodGet, "/admin/users", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	var got struct {
		Users []adminUserView `json:"users"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Users) != 2 {
		t.Fatalf("got %d users, want 2", len(got.Users))
	}
	return body, got.Users
}

func TestAdminUsersShowsUsageWithoutSecrets(t *testing.T) {
	body, users := listAdminUsers(t, fakeUsage{usage: map[string]int64{"u1": 42}})

	if users[0].UsedBytes == nil || *users[0].UsedBytes != 42 {
		t.Errorf("unexpected usage: %+v", users[0])
	}
	if users[1].UsedBytes == nil || *users[1].UsedBytes != 0 {
		t.Error("a user without files must have a usage of 0")
	}
	if strings.Contains(body, "secret") {
		t.Errorf("response contains secret data: %s", body)
	}
}

func TestAdminUsersWithoutFilesService(t *testing.T) {
	_, users := listAdminUsers(t, fakeUsage{err: errors.New("files service is down")})

	for _, user := range users {
		if user.UsedBytes != nil {
			t.Errorf("usage of %s must be unknown, got %d", user.ID, *user.UsedBytes)
		}
	}
}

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

			_, err := newUsageClient(server.URL, time.Second).UsageByUser(context.Background())
			if (err != nil) != tt.wantErr {
				t.Errorf("got error %v, want error: %v", err, tt.wantErr)
			}
		})
	}
}
