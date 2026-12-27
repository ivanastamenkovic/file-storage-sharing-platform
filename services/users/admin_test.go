package main

import "testing"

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
		got, err := parseAdminEmail(tt.value)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("%q: got %q, error %v", tt.value, got, err)
		}
	}
}
