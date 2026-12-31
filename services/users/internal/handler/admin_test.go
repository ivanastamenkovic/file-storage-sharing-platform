package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

func TestParseAdminEmail(t *testing.T) {
	tests := []struct {
		value   string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"   ", "", false},
		{" Admin@Test.com ", "admin@test.com", false},
		{"admin", "", true},
		{"Admin <admin@test.com>", "", true},
	}
	for _, tt := range tests {
		got, err := ParseAdminEmail(tt.value)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("%q: got %q, error %v", tt.value, got, err)
		}
	}
}

func TestAdminGuard(t *testing.T) {
	tests := []struct {
		name       string
		user       *model.User
		wantStatus int
		wantCalled bool
	}{
		{"no session", nil, http.StatusUnauthorized, false},
		{"regular user", &model.User{ID: "u1", Role: model.RoleUser}, http.StatusForbidden, false},
		{"account without role", &model.User{ID: "u2"}, http.StatusForbidden, false},
		{"administrator", &model.User{ID: "u3", Role: model.RoleAdmin}, http.StatusOK, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			guard := &adminGuard{currentUser: func(w http.ResponseWriter, r *http.Request) (*model.User, bool) {
				if tt.user == nil {
					writeUnauthenticated(w)
					return nil, false
				}
				return tt.user, true
			}}
			called := false
			handler := guard.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
			}))

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/users", nil))

			if rec.Code != tt.wantStatus {
				t.Errorf("status: got %d, want %d", rec.Code, tt.wantStatus)
			}
			if called != tt.wantCalled {
				t.Errorf("handler called: got %v, want %v", called, tt.wantCalled)
			}
		})
	}
}
