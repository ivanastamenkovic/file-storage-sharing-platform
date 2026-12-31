package repository

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

type AuthTokenStore struct {
	tokens *mongo.Collection
}

func NewAuthTokenStore(ctx context.Context, db *mongo.Database) (*AuthTokenStore, error) {
	c := db.Collection("auth_tokens")
	_, err := c.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "expiresAt", Value: 1}},
			Options: options.Index().SetExpireAfterSeconds(3600).SetName("expires_ttl"),
		},
		{
			Keys:    bson.D{{Key: "userId", Value: 1}, {Key: "type", Value: 1}},
			Options: options.Index().SetName("user_type"),
		},
	})
	if err != nil {
		return nil, err
	}
	return &AuthTokenStore{tokens: c}, nil
}

func (s *AuthTokenStore) Create(ctx context.Context, t *model.AuthToken) error {
	_, err := s.tokens.InsertOne(ctx, t)
	return err
}

func (s *AuthTokenStore) InvalidateUnused(ctx context.Context, userID, tokenType string) error {
	_, err := s.tokens.DeleteMany(ctx, bson.D{
		{Key: "userId", Value: userID},
		{Key: "type", Value: tokenType},
		{Key: "usedAt", Value: bson.D{{Key: "$exists", Value: false}}},
	})
	return err
}

func (s *AuthTokenStore) Consume(ctx context.Context, tokenHash, tokenType string, now time.Time) (string, error) {
	var t model.AuthToken
	err := s.tokens.FindOneAndUpdate(ctx,
		bson.D{
			{Key: "_id", Value: tokenHash},
			{Key: "type", Value: tokenType},
			{Key: "usedAt", Value: bson.D{{Key: "$exists", Value: false}}},
			{Key: "expiresAt", Value: bson.D{{Key: "$gt", Value: now}}},
		},
		bson.D{{Key: "$set", Value: bson.D{{Key: "usedAt", Value: now}}}},
	).Decode(&t)
	if err == nil {
		return t.UserID, nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return "", err
	}

	err = s.tokens.FindOne(ctx, bson.D{
		{Key: "_id", Value: tokenHash},
		{Key: "type", Value: tokenType},
		{Key: "usedAt", Value: bson.D{{Key: "$exists", Value: false}}},
		{Key: "expiresAt", Value: bson.D{{Key: "$lte", Value: now}}},
	}).Err()
	if err == nil {
		return "", model.ErrAuthTokenExpired
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", model.ErrAuthTokenInvalid
	}
	return "", err
}

func (s *AuthTokenStore) CreatedSince(ctx context.Context, userID, tokenType string, since time.Time) (bool, error) {
	err := s.tokens.FindOne(ctx, bson.D{
		{Key: "userId", Value: userID},
		{Key: "type", Value: tokenType},
		{Key: "createdAt", Value: bson.D{{Key: "$gte", Value: since}}},
	}).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
