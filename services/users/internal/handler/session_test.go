package handler

import (
	"testing"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

func TestPasswordChangeRequired(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	const maxAge = 24 * time.Hour
	expired := &model.User{PasswordChangedAt: now.Add(-maxAge)}
	valid := &model.User{PasswordChangedAt: now.Add(-time.Hour)}

	tests := []struct {
		name      string
		user      *model.User
		magicLink bool
		maxAge    time.Duration
		want      bool
	}{
		{"expired password", expired, false, maxAge, true},
		{"expired password, magic link", expired, true, maxAge, false},
		{"valid password", valid, false, maxAge, false},
		{"passwords do not expire", expired, false, 0, false},
	}
	for _, tt := range tests {
		if got := passwordChangeRequired(tt.user, tt.magicLink, now, tt.maxAge); got != tt.want {
			t.Errorf("%s: got %t, want %t", tt.name, got, tt.want)
		}
	}
}

func TestIssuedBeforePasswordChange(t *testing.T) {
	changedAt := time.Date(2026, 1, 1, 12, 0, 0, 500_000_000, time.UTC)
	second := changedAt.Truncate(time.Second)
	tests := []struct {
		name     string
		user     model.User
		issuedAt time.Time
		want     bool
	}{
		{"a second before the change", model.User{PasswordChangedAt: changedAt}, second.Add(-time.Second), true},
		{"new session issued with the change", model.User{PasswordChangedAt: changedAt}, second, false},
		{"after the change", model.User{PasswordChangedAt: changedAt}, second.Add(time.Second), false},
		{"password never changed", model.User{CreatedAt: changedAt}, second.Add(time.Hour), false},
	}
	for _, tt := range tests {
		if got := issuedBeforePasswordChange(&tt.user, tt.issuedAt); got != tt.want {
			t.Errorf("%s: got %t, want %t", tt.name, got, tt.want)
		}
	}
}
