package model

import (
	"strings"
	"testing"
)

func TestNameProblem(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"Šćepan", ""},
		{strings.Repeat("š", 100), ""},
		{strings.Repeat("š", 101), "First name can have at most 100 characters"},
		{"", "First name is required"},
	}
	for _, tt := range tests {
		if got := NameProblem(tt.name, "First name"); got != tt.want {
			t.Errorf("name with %d bytes: got %q, want %q", len(tt.name), got, tt.want)
		}
	}
}

func TestEmailProblem(t *testing.T) {
	const invalid = "Email is not valid"
	tests := map[string]string{
		"ana@test.com":                         "",
		"ana.anic+posao@mail.uns.ac.rs":        "",
		"":                                     "Email is required",
		"ana":                                  invalid,
		"ana@test":                             invalid,
		"ana@test..com":                        invalid,
		".ana@test.com":                        invalid,
		"ana..anic@test.com":                   invalid,
		"ana@test.com, iva@test.com":           invalid,
		"Ana <ana@test.com>":                   invalid,
		"ana@test.com\r\nBcc: iva@test.com":    invalid,
		"ana@test.com\n":                       invalid,
		strings.Repeat("a", 245) + "@test.com": "",
		strings.Repeat("a", 246) + "@test.com": "Email can have at most 254 characters",
	}
	for email, want := range tests {
		if got := EmailProblem(email); got != want {
			t.Errorf("%q: got %q, want %q", email, got, want)
		}
	}
}
