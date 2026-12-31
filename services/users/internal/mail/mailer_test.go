package mail

import (
	"testing"
	"time"
)

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		duration time.Duration
		want     string
	}{
		{24 * time.Hour, "24 hours"},
		{time.Hour, "1 hour"},
		{90 * time.Minute, "90 minutes"},
		{15 * time.Minute, "15 minutes"},
		{time.Minute, "1 minute"},
		{90 * time.Second, "90 seconds"},
		{time.Second, "1 second"},
	}
	for _, tt := range tests {
		if got := formatDuration(tt.duration); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.duration, got, tt.want)
		}
	}
}
