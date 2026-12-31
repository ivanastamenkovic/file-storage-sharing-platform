package model

import "time"

type PasswordAttempt struct {
	Blocked bool
	Last    bool
	Until   time.Time
}
