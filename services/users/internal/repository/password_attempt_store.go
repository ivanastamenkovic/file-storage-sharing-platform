package repository

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

type PasswordAttemptStore struct {
	attempts    *mongo.Collection
	maxAttempts int
	lockout     time.Duration
}

func NewPasswordAttemptStore(ctx context.Context, db *mongo.Database, maxAttempts int, lockout time.Duration) (*PasswordAttemptStore, error) {
	c := db.Collection("password_attempts")
	_, err := c.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "expiresAt", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(0).SetName("expires_ttl"),
	})
	if err != nil {
		return nil, err
	}
	return &PasswordAttemptStore{attempts: c, maxAttempts: maxAttempts, lockout: lockout}, nil
}

func (s *PasswordAttemptStore) Take(ctx context.Context, email string, now time.Time) (model.PasswordAttempt, error) {
	active := bson.D{{Key: "$gt", Value: bson.A{"$expiresAt", now}}}
	blocked := bson.D{{Key: "$and", Value: bson.A{
		active,
		bson.D{{Key: "$gte", Value: bson.A{"$count", s.maxAttempts}}},
	}}}
	update := mongo.Pipeline{{{Key: "$set", Value: bson.D{
		{Key: "count", Value: bson.D{{Key: "$cond", Value: bson.A{
			active, bson.D{{Key: "$add", Value: bson.A{"$count", 1}}}, 1,
		}}}},
		{Key: "expiresAt", Value: bson.D{{Key: "$cond", Value: bson.A{
			blocked, "$expiresAt", now.Add(s.lockout),
		}}}},
	}}}}

	var result struct {
		Count     int       `bson:"count"`
		ExpiresAt time.Time `bson:"expiresAt"`
	}
	err := s.attempts.FindOneAndUpdate(ctx,
		bson.D{{Key: "_id", Value: model.HashToken(email)}},
		update,
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&result)
	if err != nil {
		return model.PasswordAttempt{}, err
	}
	return model.PasswordAttempt{
		Blocked: result.Count > s.maxAttempts,
		Last:    result.Count == s.maxAttempts,
		Until:   result.ExpiresAt,
	}, nil
}

func (s *PasswordAttemptStore) Reset(ctx context.Context, email string) error {
	_, err := s.attempts.DeleteOne(ctx, bson.D{{Key: "_id", Value: model.HashToken(email)}})
	return err
}
