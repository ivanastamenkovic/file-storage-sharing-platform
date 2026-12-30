package main

import (
	"context"
	"log"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type passwordAttempt struct {
	Blocked bool
	Last    bool
	Until   time.Time
}

type passwordAttemptLimiter interface {
	Take(ctx context.Context, email string, now time.Time) (passwordAttempt, error)
	Reset(ctx context.Context, email string) error
}

type passwordAttemptStore struct {
	attempts    *mongo.Collection
	maxAttempts int
	lockout     time.Duration
}

func newPasswordAttemptStore(ctx context.Context, db *mongo.Database, maxAttempts int, lockout time.Duration) (*passwordAttemptStore, error) {
	c := db.Collection("password_attempts")
	_, err := c.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "expiresAt", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(0).SetName("expires_ttl"),
	})
	if err != nil {
		return nil, err
	}
	return &passwordAttemptStore{attempts: c, maxAttempts: maxAttempts, lockout: lockout}, nil
}

func (s *passwordAttemptStore) Take(ctx context.Context, email string, now time.Time) (passwordAttempt, error) {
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
		bson.D{{Key: "_id", Value: hashToken(email)}},
		update,
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&result)
	if err != nil {
		return passwordAttempt{}, err
	}
	return passwordAttempt{
		Blocked: result.Count > s.maxAttempts,
		Last:    result.Count == s.maxAttempts,
		Until:   result.ExpiresAt,
	}, nil
}

func (s *passwordAttemptStore) Reset(ctx context.Context, email string) error {
	_, err := s.attempts.DeleteOne(ctx, bson.D{{Key: "_id", Value: hashToken(email)}})
	return err
}

func writePasswordLocked(w http.ResponseWriter, until, now time.Time) {
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(until.Sub(now).Seconds()))))
	httpx.WriteJSON(w, http.StatusTooManyRequests, errorBody{
		Error:   "PASSWORD_LOCKED",
		Message: "Too many wrong passwords. Try again later, reset your password or use a magic link.",
	})
}

func logPasswordLocked(userID string, until time.Time) {
	log.Printf("event=password_locked at=%s user_id=%q blocked_until=%s",
		time.Now().UTC().Format(time.RFC3339), userID, until.UTC().Format(time.RFC3339))
}
