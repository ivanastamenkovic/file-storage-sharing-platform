package model

import "time"

// loginChallenge is created after a correct email + password and is
// completed by proving possession of the OTP sent by email.
type LoginChallenge struct {
	ID        string     `bson:"_id"`
	UserID    string     `bson:"userId"`
	OTPHash   string     `bson:"otpHash"`
	ExpiresAt time.Time  `bson:"expiresAt"`
	Attempts  int        `bson:"attempts"`
	Used      bool       `bson:"used"`
	CreatedAt time.Time  `bson:"createdAt"`
	UsedAt    *time.Time `bson:"usedAt,omitempty"`
}
