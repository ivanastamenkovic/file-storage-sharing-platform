package model

import "time"

const (
	StatusPending = "PENDING"
	StatusActive  = "ACTIVE"
)

const (
	RoleUser  = "USER"
	RoleAdmin = "ADMIN"
)

type Confirmation struct {
	TokenHash string    `bson:"tokenHash"`
	ExpiresAt time.Time `bson:"expiresAt"`
}

type User struct {
	ID                 string        `bson:"_id"`
	FirstName          string        `bson:"firstName"`
	LastName           string        `bson:"lastName"`
	Email              string        `bson:"email"`
	PasswordHash       string        `bson:"passwordHash"`
	Status             string        `bson:"status"`
	StorageQuotaBytes  int64         `bson:"storageQuotaBytes"`
	Role               string        `bson:"role"`
	CreatedAt          time.Time     `bson:"createdAt"`
	PasswordChangedAt  time.Time     `bson:"passwordChangedAt"`
	MustChangePassword bool          `bson:"mustChangePassword"`
	ActivatedAt        *time.Time    `bson:"activatedAt,omitempty"`
	Confirmation       *Confirmation `bson:"confirmation,omitempty"`
}

func (u *User) PasswordSetAt() time.Time {
	if u.PasswordChangedAt.IsZero() {
		return u.CreatedAt
	}
	return u.PasswordChangedAt
}

func (u *User) PasswordExpired(now time.Time, maxAge time.Duration) bool {
	if u.MustChangePassword {
		return true
	}
	return maxAge > 0 && !now.Before(u.PasswordSetAt().Add(maxAge))
}

func (u *User) EffectiveRole() string {
	if u.Role == RoleAdmin {
		return RoleAdmin
	}
	return RoleUser
}
