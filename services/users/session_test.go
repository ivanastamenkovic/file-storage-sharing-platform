package main

import (
	"testing"
	"time"
)

func TestIssuedBeforePasswordChange(t *testing.T) {
	changedAt := time.Date(2026, 1, 1, 12, 0, 0, 500_000_000, time.UTC)
	second := changedAt.Truncate(time.Second)
	tests := []struct {
		name     string
		user     User
		issuedAt time.Time
		want     bool
	}{
		{"a second before the change", User{PasswordChangedAt: changedAt}, second.Add(-time.Second), true},
		{"new session issued with the change", User{PasswordChangedAt: changedAt}, second, false},
		{"after the change", User{PasswordChangedAt: changedAt}, second.Add(time.Second), false},
		{"password never changed", User{CreatedAt: changedAt}, second.Add(time.Hour), false},
	}
	for _, tt := range tests {
		if got := issuedBeforePasswordChange(&tt.user, tt.issuedAt); got != tt.want {
			t.Errorf("%s: got %t, want %t", tt.name, got, tt.want)
		}
	}
}
