package httpx

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLogInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   any
		want   string
	}{
		{"invalid fields", http.StatusBadRequest, map[string]any{
			"error":  "VALIDATION_ERROR",
			"fields": map[string]string{"password": "too short", "email": "not valid"},
		}, `method=POST path="/register" user_id="u1" code="VALIDATION_ERROR" fields="email,password"`},
		{"invalid body", http.StatusBadRequest, map[string]string{"error": "INVALID_BODY"},
			`code="INVALID_BODY" fields=""`},
		{"valid input", http.StatusCreated, map[string]string{"id": "1"}, ""},
		{"wrong password", http.StatusUnauthorized, map[string]string{"error": "INVALID_CREDENTIALS"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			previous := log.Writer()
			log.SetOutput(&out)
			defer log.SetOutput(previous)

			handler := LogInvalidInput(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				WriteJSON(w, tt.status, tt.body)
			}))
			req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(`{"password":"secret-value"}`))
			req.Header.Set("X-User-Id", "u1")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.status || rec.Body.Len() == 0 {
				t.Errorf("response was changed: status %d, body %q", rec.Code, rec.Body)
			}
			if tt.want == "" && out.Len() > 0 {
				t.Errorf("unexpected log: %s", out.String())
			}
			if !strings.Contains(out.String(), tt.want) {
				t.Errorf("got %q, want %q", out.String(), tt.want)
			}
			if strings.Contains(out.String(), "secret-value") {
				t.Error("the log contains a value entered by the user")
			}
		})
	}
}
