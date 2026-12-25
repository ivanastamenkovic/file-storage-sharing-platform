package model

import (
	"mime"
	"net/http"
	"path"
	"strings"
)

const MaxFileSize int64 = 25 << 20

// SniffLength odredjuje koliko byte-ova gleda DetectContentType
const SniffLength = 512

// allowedFileTypes mapira content type iz byte-ova fajla na dozvoljene ekstenzije
var allowedFileTypes = map[string][]string{
	"text/plain":      {".txt"},
	"image/png":       {".png"},
	"image/jpeg":      {".jpg", ".jpeg"},
	"image/gif":       {".gif"},
	"image/webp":      {".webp"},
	"application/pdf": {".pdf"},
}

// ValidateFileContent proverava tip fajla po contentu i imenu
func ValidateFileContent(name string, head []byte) (string, error) {
	detected, _, err := mime.ParseMediaType(http.DetectContentType(head))
	if err != nil {
		return "", ErrUnsupportedFileType
	}

	extensions, ok := allowedFileTypes[detected]
	if !ok {
		return "", ErrUnsupportedFileType
	}

	ext := strings.ToLower(path.Ext(name))
	for _, allowed := range extensions {
		if ext == allowed {
			return detected, nil
		}
	}
	return "", ErrUnsupportedFileType
}

func ValidateFileExtension(name, contentType string) error {
	ext := strings.ToLower(path.Ext(name))
	for _, allowed := range allowedFileTypes[contentType] {
		if ext == allowed {
			return nil
		}
	}
	return ErrUnsupportedFileType
}
