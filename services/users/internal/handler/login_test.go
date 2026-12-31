package handler

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

func TestSessionResponseContainsRole(t *testing.T) {
	svc := &loginService{jwtSecret: []byte("test-secret-0123456789-0123456789"), sessionTTL: time.Hour}
	resp, err := svc.issueSession(&model.User{ID: "u1", Role: model.RoleAdmin}, time.Now(), false)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		User struct {
			Role string `json:"role"`
		} `json:"user"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got.User.Role != model.RoleAdmin {
		t.Fatalf("got %q, want %q", got.User.Role, model.RoleAdmin)
	}
}
