package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/auth"
)

func TestRequireAuthChecksSession(t *testing.T) {
	secret := []byte(strings.Repeat("s", 32))
	now := time.Now()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, auth.Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "user-1",
			Issuer:    auth.SessionIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			ID:        "session-1",
		},
	}).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		answer string
		want   int
	}{
		{"active session", `{"revoked": false, "passwordExpired": false}`, http.StatusOK},
		{"revoked session", `{"revoked": true, "passwordExpired": false}`, http.StatusUnauthorized},
		{"expired password", `{"revoked": false, "passwordExpired": true}`, http.StatusForbidden},
		{"incomplete answer", `{"revoked": false}`, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tt.answer))
			}))
			defer users.Close()

			reached := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reached = r.Header.Get("X-User-Id") == "user-1"
			})
			handler := requireAuth(secret, newSessionChecker(users.URL, time.Second), newRateLimiter(10, time.Minute), next)

			req := httptest.NewRequest(http.MethodGet, "/api/files/folders", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Errorf("got %d, want %d", rec.Code, tt.want)
			}
			if reached != (tt.want == http.StatusOK) {
				t.Errorf("handler reached: %t", reached)
			}
		})
	}
}
