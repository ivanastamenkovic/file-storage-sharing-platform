package model

import "time"

const (
	TokenPasswordReset = "password_reset"
	TokenMagicLink     = "magic_link"
)

type AuthToken struct {
	TokenHash string     `bson:"_id"`
	UserID    string     `bson:"userId"`
	Type      string     `bson:"type"`
	ExpiresAt time.Time  `bson:"expiresAt"`
	CreatedAt time.Time  `bson:"createdAt"`
	UsedAt    *time.Time `bson:"usedAt,omitempty"`
}
