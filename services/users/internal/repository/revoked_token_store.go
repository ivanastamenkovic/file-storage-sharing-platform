package repository

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type revokedToken struct {
	JTI       string    `bson:"_id"`
	UserID    string    `bson:"userId"`
	ExpiresAt time.Time `bson:"expiresAt"`
	RevokedAt time.Time `bson:"revokedAt"`
}

type RevokedTokenStore struct {
	tokens *mongo.Collection
}

func NewRevokedTokenStore(ctx context.Context, db *mongo.Database) (*RevokedTokenStore, error) {
	c := db.Collection("revoked_tokens")
	_, err := c.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "expiresAt", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(0).SetName("expires_ttl"),
	})
	if err != nil {
		return nil, err
	}
	return &RevokedTokenStore{tokens: c}, nil
}

func (s *RevokedTokenStore) Revoke(ctx context.Context, jti, userID string, expiresAt, now time.Time) error {
	_, err := s.tokens.InsertOne(ctx, &revokedToken{
		JTI:       jti,
		UserID:    userID,
		ExpiresAt: expiresAt,
		RevokedAt: now,
	})
	if mongo.IsDuplicateKeyError(err) {
		return nil
	}
	return err
}

func (s *RevokedTokenStore) IsRevoked(ctx context.Context, jti string) (bool, error) {
	err := s.tokens.FindOne(ctx, bson.D{{Key: "_id", Value: jti}}).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
