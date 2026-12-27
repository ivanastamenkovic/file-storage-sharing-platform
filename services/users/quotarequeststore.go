package main

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	QuotaRequestPending  = "PENDING"
	QuotaRequestApproved = "APPROVED"
	QuotaRequestRejected = "REJECTED"
)

var (
	ErrQuotaRequestPending  = errors.New("user already has a pending quota request")
	ErrQuotaRequestNotFound = errors.New("quota request not found")
	ErrQuotaRequestDecided  = errors.New("quota request has already been decided")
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

type quotaRequestStore struct {
	requests *mongo.Collection
}

func newQuotaRequestStore(ctx context.Context, db *mongo.Database) (*quotaRequestStore, error) {
	requests := db.Collection("quota_requests")
	_, err := requests.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{{Key: "userId", Value: 1}},
			Options: options.Index().
				SetUnique(true).
				SetPartialFilterExpression(bson.D{{Key: "status", Value: QuotaRequestPending}}).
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
	return &quotaRequestStore{requests: requests}, nil
}

func (s *quotaRequestStore) Create(ctx context.Context, request *QuotaRequest) error {
	_, err := s.requests.InsertOne(ctx, request)
	if mongo.IsDuplicateKeyError(err) {
		return ErrQuotaRequestPending
	}
	return err
}

func (s *quotaRequestStore) ListByUser(ctx context.Context, userID string) ([]QuotaRequest, error) {
	cursor, err := s.requests.Find(ctx,
		bson.D{{Key: "userId", Value: userID}},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	requests := []QuotaRequest{}
	if err := cursor.All(ctx, &requests); err != nil {
		return nil, err
	}
	return requests, nil
}

func (s *quotaRequestStore) ListAll(ctx context.Context, status string) ([]QuotaRequestWithUser, error) {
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
	requests := []QuotaRequestWithUser{}
	if err := cursor.All(ctx, &requests); err != nil {
		return nil, err
	}
	return requests, nil
}

func (s *quotaRequestStore) Decide(ctx context.Context, id, status, adminID string, now time.Time) (*QuotaRequest, error) {
	var request QuotaRequest
	err := s.requests.FindOneAndUpdate(ctx,
		bson.D{{Key: "_id", Value: id}, {Key: "status", Value: QuotaRequestPending}},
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
		return nil, ErrQuotaRequestNotFound
	}
	return nil, ErrQuotaRequestDecided
}

func (s *quotaRequestStore) Reopen(ctx context.Context, id string) error {
	_, err := s.requests.UpdateOne(ctx,
		bson.D{{Key: "_id", Value: id}, {Key: "status", Value: QuotaRequestApproved}},
		bson.D{
			{Key: "$set", Value: bson.D{{Key: "status", Value: QuotaRequestPending}}},
			{Key: "$unset", Value: bson.D{{Key: "decidedAt", Value: ""}, {Key: "decidedBy", Value: ""}}},
		},
	)
	return err
}
