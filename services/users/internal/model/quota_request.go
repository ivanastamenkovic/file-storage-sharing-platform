package model

import "time"

const (
	QuotaRequestPending  = "PENDING"
	QuotaRequestApproved = "APPROVED"
	QuotaRequestRejected = "REJECTED"
)

type QuotaRequest struct {
	ID                  string     `bson:"_id" json:"id"`
	UserID              string     `bson:"userId" json:"userId"`
	CurrentQuotaBytes   int64      `bson:"currentQuotaBytes" json:"currentQuotaBytes"`
	RequestedQuotaBytes int64      `bson:"requestedQuotaBytes" json:"requestedQuotaBytes"`
	Status              string     `bson:"status" json:"status"`
	CreatedAt           time.Time  `bson:"createdAt" json:"createdAt"`
	DecidedAt           *time.Time `bson:"decidedAt,omitempty" json:"decidedAt,omitempty"`
	DecidedBy           string     `bson:"decidedBy,omitempty" json:"-"`
}

type QuotaRequestWithUser struct {
	QuotaRequest `bson:",inline"`
	User         struct {
		FirstName string `bson:"firstName" json:"firstName"`
		LastName  string `bson:"lastName" json:"lastName"`
		Email     string `bson:"email" json:"email"`
	} `bson:"user" json:"user"`
}
