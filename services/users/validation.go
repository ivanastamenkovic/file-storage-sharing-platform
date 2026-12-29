package main

import (
	"fmt"
	"regexp"
	"unicode/utf8"
)

const (
	maxNameLen  = 100
	maxEmailLen = 254
)

var emailPattern = regexp.MustCompile(`^[a-z0-9_%+'-]+(\.[a-z0-9_%+'-]+)*@[a-z0-9-]+(\.[a-z0-9-]+)+$`)

func nameProblem(name, label string) string {
	if name == "" {
		return label + " is required"
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		return fmt.Sprintf("%s can have at most %d characters", label, maxNameLen)
	}
	return ""
}

func emailProblem(email string) string {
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
