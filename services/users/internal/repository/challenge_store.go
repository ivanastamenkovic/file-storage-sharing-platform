package repository

import (
	"context"
	"crypto/subtle"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

type ChallengeStore struct {
	challenges *mongo.Collection
}

func NewChallengeStore(ctx context.Context, db *mongo.Database) (*ChallengeStore, error) {
	c := db.Collection("login_challenges")
	// Mongo removes challenges an hour after they expire; until then an
	// expired code still gets a clear "expired" answer instead of "invalid".
	_, err := c.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "expiresAt", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(3600).SetName("expires_ttl"),
	})
	if err != nil {
		return nil, err
	}
	return &ChallengeStore{challenges: c}, nil
}

func (s *ChallengeStore) Create(ctx context.Context, c *model.LoginChallenge) error {
	_, err := s.challenges.InsertOne(ctx, c)
	return err
}

// Consume checks the code and marks the challenge as used. It returns the
// user id on success, and the number of attempts left on a wrong code.
func (s *ChallengeStore) Consume(ctx context.Context, id, otp string, now time.Time, maxAttempts int) (string, int, error) {
	var c model.LoginChallenge
	// Count the attempt atomically before comparing, so parallel guesses
	// cannot get around the attempt limit.
	err := s.challenges.FindOneAndUpdate(ctx,
		bson.D{{Key: "_id", Value: id}, {Key: "used", Value: false}},
		bson.D{{Key: "$inc", Value: bson.D{{Key: "attempts", Value: 1}}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", 0, model.ErrOTPInvalid
	}
	if err != nil {
		return "", 0, err
	}

	if !now.Before(c.ExpiresAt) {
		return "", 0, model.ErrOTPExpired
	}
	if c.Attempts > maxAttempts {
		_, _ = s.challenges.UpdateOne(ctx, bson.D{{Key: "_id", Value: id}},
			bson.D{{Key: "$set", Value: bson.D{{Key: "used", Value: true}}}})
		return "", 0, model.ErrOTPTooManyAttempt
	}
	if subtle.ConstantTimeCompare([]byte(model.HashOTP(id, otp)), []byte(c.OTPHash)) != 1 {
		return "", maxAttempts - c.Attempts, model.ErrOTPInvalid
	}

	res, err := s.challenges.UpdateOne(ctx,
		bson.D{{Key: "_id", Value: id}, {Key: "used", Value: false}},
		bson.D{{Key: "$set", Value: bson.D{{Key: "used", Value: true}, {Key: "usedAt", Value: now}}}},
	)
	if err != nil {
		return "", 0, err
	}
	if res.ModifiedCount == 0 {
		// Another request used this code first.
		return "", 0, model.ErrOTPInvalid
	}
	return c.UserID, 0, nil
}
