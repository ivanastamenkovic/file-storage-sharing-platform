package model

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateFileName(t *testing.T) {
	got, err := ValidateFileName("  izvestaj.pdf ")
	if err != nil || got != "izvestaj.pdf" {
		t.Fatalf("expected trimmed name, got %q, %v", got, err)
	}

	for _, bad := range []string{"", "   ", "a/b.txt", "..", strings.Repeat("a", 256)} {
		_, err := ValidateFileName(bad)
		var appErr *AppError
		if !errors.As(err, &appErr) || appErr.Code != "INVALID_FILE_NAME" {
			t.Errorf("name %q: expected INVALID_FILE_NAME, got %v", bad, err)
		}
	}
}

func TestValidateFileContent(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	jpeg := []byte("\xff\xd8\xff\xe0\x00\x10JFIF")
	gif := []byte("GIF89a\x01\x00\x01\x00")
	webp := []byte("RIFF\x00\x00\x00\x00WEBPVP8 ")
	pdf := []byte("%PDF-1.7\n")
	text := []byte("hello, world\n")

	tests := []struct {
		name    string
		file    string
		content []byte
		want    string
		wantErr bool
	}{
		{"png", "a.png", png, "image/png", false},
		{"jpeg upper-case extension", "a.JPG", jpeg, "image/jpeg", false},
		{"jpeg long extension", "a.jpeg", jpeg, "image/jpeg", false},
		{"gif", "a.gif", gif, "image/gif", false},
		{"webp", "a.webp", webp, "image/webp", false},
		{"pdf", "a.pdf", pdf, "application/pdf", false},
		{"text", "a.txt", text, "text/plain", false},
		{"empty text file", "a.txt", nil, "text/plain", false},

		{"png content with txt extension", "a.txt", png, "", true},
		{"text content with png extension", "a.png", text, "", true},
		{"html disguised as txt", "a.txt", []byte("<html><body>hi</body></html>"), "", true},
		{"no extension", "a", text, "", true},
		{"executable", "a.exe", []byte("MZ\x90\x00"), "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ValidateFileContent(tt.file, tt.content)
			if tt.wantErr {
				if !errors.Is(err, ErrUnsupportedFileType) {
					t.Fatalf("expected ErrUnsupportedFileType, got %v", err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
