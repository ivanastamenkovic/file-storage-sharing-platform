package model

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxFolderNameLength = 255
	MaxFileNameLength   = 255
)

func ValidateFolderName(name string) (string, error) {
	return validateName(name, "Folder", "INVALID_FOLDER_NAME", MaxFolderNameLength)
}

func ValidateFileName(name string) (string, error) {
	return validateName(name, "File", "INVALID_FILE_NAME", MaxFileNameLength)
}

func badName(code, msg string) *AppError {
	return &AppError{Status: 400, Code: code, Message: msg}
}

func validateName(name, label, code string, maxLength int) (string, error) {
	name = strings.TrimSpace(name)

	if name == "" {
		return "", badName(code, label+" name must not be empty")
	}
	if utf8.RuneCountInString(name) > maxLength {
		return "", badName(code, label+" name is too long")
	}
	if name == "." || name == ".." {
		return "", badName(code, label+" name is not allowed")
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return "", badName(code, label+` name must not contain any of / \ : * ? " < > |`)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", badName(code, label+" name must not contain control characters")
		}
	}

	return name, nil
}
