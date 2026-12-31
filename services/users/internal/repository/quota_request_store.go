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

type QuotaRequestStore struct {
	requests *mongo.Collection
}

func NewQuotaRequestStore(ctx context.Context, db *mongo.Database) (*QuotaRequestStore, error) {
	requests := db.Collection("quota_requests")
	_, err := requests.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{{Key: "userId", Value: 1}},
			Options: options.Index().
				SetUnique(true).
				SetPartialFilterExpression(bson.D{{Key: "status", Value: model.QuotaRequestPending}}).
				SetName("one_pending_per_user"),
		},
		{
			Keys:    bson.D{{Key: "userId", Value: 1}, {Key: "createdAt", Value: -1}},
			Options: options.Index().SetName("user_newest_first"),
		},
		{
			Keys:    bson.D{{Key: "status", Value: 1}, {Key: "createdAt", Value: -1}},
			Options: options.Index().SetName("status_newest_first"),
		},
	})
	if err != nil {
		return nil, err
	}
	return &QuotaRequestStore{requests: requests}, nil
}

func (s *QuotaRequestStore) Create(ctx context.Context, request *model.QuotaRequest) error {
	_, err := s.requests.InsertOne(ctx, request)
	if mongo.IsDuplicateKeyError(err) {
		return model.ErrQuotaRequestPending
	}
	return err
}

func (s *QuotaRequestStore) ListByUser(ctx context.Context, userID string) ([]model.QuotaRequest, error) {
	cursor, err := s.requests.Find(ctx,
		bson.D{{Key: "userId", Value: userID}},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	requests := []model.QuotaRequest{}
	if err := cursor.All(ctx, &requests); err != nil {
		return nil, err
	}
	return requests, nil
}

func (s *QuotaRequestStore) ListAll(ctx context.Context, status string) ([]model.QuotaRequestWithUser, error) {
	filter := bson.D{}
	if status != "" {
		filter = bson.D{{Key: "status", Value: status}}
	}
	cursor, err := s.requests.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: filter}},
		{{Key: "$sort", Value: bson.D{{Key: "createdAt", Value: -1}}}},
		{{Key: "$lookup", Value: bson.D{
			{Key: "from", Value: "users"},
			{Key: "localField", Value: "userId"},
			{Key: "foreignField", Value: "_id"},
			{Key: "pipeline", Value: mongo.Pipeline{
				{{Key: "$project", Value: bson.D{
					{Key: "firstName", Value: 1},
					{Key: "lastName", Value: 1},
					{Key: "email", Value: 1},
				}}},
			}},
			{Key: "as", Value: "user"},
		}}},
		{{Key: "$unwind", Value: "$user"}},
	})
	if err != nil {
		return nil, err
	}
	requests := []model.QuotaRequestWithUser{}
	if err := cursor.All(ctx, &requests); err != nil {
		return nil, err
	}
	return requests, nil
}

func (s *QuotaRequestStore) Decide(ctx context.Context, id, status, adminID string, now time.Time) (*model.QuotaRequest, error) {
	var request model.QuotaRequest
	err := s.requests.FindOneAndUpdate(ctx,
		bson.D{{Key: "_id", Value: id}, {Key: "status", Value: model.QuotaRequestPending}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: status},
			{Key: "decidedAt", Value: now},
			{Key: "decidedBy", Value: adminID},
		}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&request)
	if err == nil {
		return &request, nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}

	count, err := s.requests.CountDocuments(ctx, bson.D{{Key: "_id", Value: id}})
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, model.ErrQuotaRequestNotFound
	}
	return nil, model.ErrQuotaRequestDecided
}

func (s *QuotaRequestStore) Reopen(ctx context.Context, id string) error {
	_, err := s.requests.UpdateOne(ctx,
		bson.D{{Key: "_id", Value: id}, {Key: "status", Value: model.QuotaRequestApproved}},
		bson.D{
			{Key: "$set", Value: bson.D{{Key: "status", Value: model.QuotaRequestPending}}},
			{Key: "$unset", Value: bson.D{{Key: "decidedAt", Value: ""}, {Key: "decidedBy", Value: ""}}},
		},
	)
	return err
}
