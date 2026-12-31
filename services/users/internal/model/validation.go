package model

import (
	"fmt"
	"regexp"
	"unicode"
	"unicode/utf8"
)

const (
	maxNameLen       = 100
	maxEmailLen      = 254
	minPasswordLen   = 8
	maxPasswordBytes = 72
)

var emailPattern = regexp.MustCompile(`^[a-z0-9_%+'-]+(\.[a-z0-9_%+'-]+)*@[a-z0-9-]+(\.[a-z0-9-]+)+$`)

func NameProblem(name, label string) string {
	if name == "" {
		return label + " is required"
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		return fmt.Sprintf("%s can have at most %d characters", label, maxNameLen)
	}
	return ""
}

func EmailProblem(email string) string {
	if email == "" {
		return "Email is required"
	}
	if utf8.RuneCountInString(email) > maxEmailLen {
		return fmt.Sprintf("Email can have at most %d characters", maxEmailLen)
	}
	if !emailPattern.MatchString(email) {
		return "Email is not valid"
	}
	return ""
}

func PasswordWeakness(p string) string {
	if len([]rune(p)) < minPasswordLen {
		return "Password must be at least 8 characters long"
	}
	if len(p) > maxPasswordBytes {
		return "Password must be at most 72 bytes long"
	}
	var upper, lower, digit, special bool
	for _, r := range p {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r) || unicode.IsSpace(r):
			special = true
		}
	}
	if !upper || !lower || !digit || !special {
		return "Password must contain an uppercase letter, a lowercase letter, a digit and a special character"
	}
	return ""
}
