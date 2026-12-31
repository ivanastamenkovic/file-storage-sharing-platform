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

type UserStore struct {
	users *mongo.Collection
}

func NewUserStore(ctx context.Context, db *mongo.Database) (*UserStore, error) {
	users := db.Collection("users")
	_, err := users.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "email", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("email_unique"),
		},
		{
			Keys:    bson.D{{Key: "confirmation.tokenHash", Value: 1}},
			Options: options.Index().SetSparse(true).SetName("confirmation_token"),
		},
	})
	if err != nil {
		return nil, err
	}
	return &UserStore{users: users}, nil
}

func (s *UserStore) Create(ctx context.Context, u *model.User) error {
	_, err := s.users.InsertOne(ctx, u)
	if mongo.IsDuplicateKeyError(err) {
		return model.ErrEmailTaken
	}
	return err
}

func (s *UserStore) findOne(ctx context.Context, filter bson.D) (*model.User, error) {
	var u model.User
	err := s.users.FindOne(ctx, filter).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, model.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *UserStore) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	return s.findOne(ctx, bson.D{{Key: "email", Value: email}})
}

func (s *UserStore) FindByID(ctx context.Context, id string) (*model.User, error) {
	return s.findOne(ctx, bson.D{{Key: "_id", Value: id}})
}

func (s *UserStore) Delete(ctx context.Context, id string) error {
	_, err := s.users.DeleteOne(ctx, bson.D{{Key: "_id", Value: id}})
	return err
}

func (s *UserStore) SetPassword(ctx context.Context, id, passwordHash string, now time.Time) error {
	res, err := s.users.UpdateOne(ctx,
		bson.D{{Key: "_id", Value: id}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "passwordHash", Value: passwordHash},
			{Key: "passwordChangedAt", Value: now},
			{Key: "mustChangePassword", Value: false},
		}}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return model.ErrUserNotFound
	}
	return nil
}

func (s *UserStore) Activate(ctx context.Context, tokenHash string, now time.Time) error {
	var u model.User
	err := s.users.FindOne(ctx, bson.D{
		{Key: "confirmation.tokenHash", Value: tokenHash},
		{Key: "status", Value: model.StatusPending},
	}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return model.ErrInvalidToken
	}
	if err != nil {
		return err
	}
	if !now.Before(u.Confirmation.ExpiresAt) {
		return model.ErrTokenExpired
	}

	res, err := s.users.UpdateOne(ctx,
		bson.D{
			{Key: "_id", Value: u.ID},
			{Key: "status", Value: model.StatusPending},
			{Key: "confirmation.tokenHash", Value: tokenHash},
		},
		bson.D{
			{Key: "$set", Value: bson.D{
				{Key: "status", Value: model.StatusActive},
				{Key: "activatedAt", Value: now},
			}},
			{Key: "$unset", Value: bson.D{{Key: "confirmation", Value: ""}}},
		},
	)
	if err != nil {
		return err
	}
	if res.ModifiedCount == 0 {
		return model.ErrInvalidToken
	}
	return nil
}

func (s *UserStore) GrantAdmin(ctx context.Context, email string) (string, error) {
	var u model.User
	err := s.users.FindOneAndUpdate(ctx,
		bson.D{
			{Key: "email", Value: email},
			{Key: "status", Value: model.StatusActive},
			{Key: "role", Value: bson.D{{Key: "$ne", Value: model.RoleAdmin}}},
		},
		bson.D{{Key: "$set", Value: bson.D{{Key: "role", Value: model.RoleAdmin}}}},
	).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", model.ErrUserNotFound
	}
	if err != nil {
		return "", err
	}
	return u.ID, nil
}

func (s *UserStore) List(ctx context.Context) ([]model.User, error) {
	cursor, err := s.users.Find(ctx, bson.D{}, options.Find().
		SetProjection(bson.D{
			{Key: "firstName", Value: 1},
			{Key: "lastName", Value: 1},
			{Key: "email", Value: 1},
			{Key: "storageQuotaBytes", Value: 1},
		}).
		SetSort(bson.D{{Key: "email", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	users := []model.User{}
	if err := cursor.All(ctx, &users); err != nil {
		return nil, err
	}
	return users, nil
}

func (s *UserStore) SetQuota(ctx context.Context, id string, quotaBytes int64) error {
	res, err := s.users.UpdateOne(ctx,
		bson.D{{Key: "_id", Value: id}},
		bson.D{{Key: "$set", Value: bson.D{{Key: "storageQuotaBytes", Value: quotaBytes}}}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return model.ErrUserNotFound
	}
	return nil
}
