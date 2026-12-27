package main

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const QuotaRequestPending = "PENDING"

var ErrQuotaRequestPending = errors.New("user already has a pending quota request")

type QuotaRequest struct {
	ID                  string    `bson:"_id" json:"id"`
	UserID              string    `bson:"userId" json:"userId"`
	CurrentQuotaBytes   int64     `bson:"currentQuotaBytes" json:"currentQuotaBytes"`
	RequestedQuotaBytes int64     `bson:"requestedQuotaBytes" json:"requestedQuotaBytes"`
	Status              string    `bson:"status" json:"status"`
	CreatedAt           time.Time `bson:"createdAt" json:"createdAt"`
}

type quotaRequestStore struct {
	requests *mongo.Collection
}

func newQuotaRequestStore(ctx context.Context, db *mongo.Database) (*quotaRequestStore, error) {
	requests := db.Collection("quota_requests")
	_, err := requests.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "userId", Value: 1}},
		Options: options.Index().
			SetUnique(true).
			SetPartialFilterExpression(bson.D{{Key: "status", Value: QuotaRequestPending}}).
			SetName("one_pending_per_user"),
	})
	if err != nil {
		return nil, err
	}
	return &quotaRequestStore{requests: requests}, nil
}

func (s *quotaRequestStore) Create(ctx context.Context, request *QuotaRequest) error {
	_, err := s.requests.InsertOne(ctx, request)
	if mongo.IsDuplicateKeyError(err) {
		return ErrQuotaRequestPending
	}
	return err
}
