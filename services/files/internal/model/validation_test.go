package model

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateFolderName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"plain name", "Slike", "Slike", false},
		{"trims surrounding spaces", "  Slike  ", "Slike", false},
		{"cyrillic", "Фотографије", "Фотографије", false},
		{"serbian latin letters", "Čačak šuma đak", "Čačak šuma đak", false},
		{"max length", strings.Repeat("a", 255), strings.Repeat("a", 255), false},
		{"max length cyrillic", strings.Repeat("ш", 255), strings.Repeat("ш", 255), false},

		{"empty", "", "", true},
		{"only spaces", "   ", "", true},
		{"too long", strings.Repeat("a", 256), "", true},
		{"single dot", ".", "", true},
		{"double dot", "..", "", true},
		{"slash", "a/b", "", true},
		{"backslash", `a\b`, "", true},
		{"colon", "a:b", "", true},
		{"asterisk", "a*b", "", true},
		{"question mark", "a?b", "", true},
		{"quote", `a"b`, "", true},
		{"less than", "a<b", "", true},
		{"greater than", "a>b", "", true},
		{"pipe", "a|b", "", true},
		{"control character", "a\x00b", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ValidateFolderName(tt.input)

			if tt.wantErr {
				var appErr *AppError
				if !errors.As(err, &appErr) {
					t.Fatalf("expected *AppError, got %v", err)
				}
				if appErr.Code != "INVALID_FOLDER_NAME" || appErr.Status != 400 {
					t.Fatalf("unexpected error: %+v", appErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
