package repository

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/model"
)

const filesCollection = "files"

type FileRepository struct {
	coll *mongo.Collection
}

func NewFileRepository(ctx context.Context, db *mongo.Database) (*FileRepository, error) {
	coll := db.Collection(filesCollection)

	// Baza garantuje da u istom folderu ne postoje dve datoteke sa istim imenom.
	_, err := coll.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "owner_id", Value: 1},
			{Key: "parent_id", Value: 1},
			{Key: "name", Value: 1},
		},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return nil, err
	}

	return &FileRepository{coll: coll}, nil
}

func (r *FileRepository) Create(ctx context.Context, f *model.File) error {
	_, err := r.coll.InsertOne(ctx, f)
	if mongo.IsDuplicateKeyError(err) {
		return model.ErrFileExists
	}
	return err
}

func (r *FileRepository) FindByID(ctx context.Context, id string) (*model.File, error) {
	var f model.File
	err := r.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&f)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *FileRepository) ListByParent(ctx context.Context, ownerID, parentID string) ([]model.File, error) {
	cursor, err := r.coll.Find(ctx,
		bson.M{"owner_id": ownerID, "parent_id": parentID},
		options.Find().SetSort(bson.D{{Key: "name", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}

	files := []model.File{}
	if err := cursor.All(ctx, &files); err != nil {
		return nil, err
	}
	return files, nil
}

// UsedBytes vraca ukupnu velicinu svih fajlova koje korisnik ima
func (r *FileRepository) UsedBytes(ctx context.Context, ownerID string) (int64, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.D{{Key: "owner_id", Value: ownerID}}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: nil},
			{Key: "total", Value: bson.D{{Key: "$sum", Value: "$size"}}},
		}}},
	}

	cursor, err := r.coll.Aggregate(ctx, pipeline)
	if err != nil {
		return 0, err
	}

	var result []struct {
		Total int64 `bson:"total"`
	}
	if err := cursor.All(ctx, &result); err != nil {
		return 0, err
	}
	if len(result) == 0 {
		return 0, nil
	}
	return result[0].Total, nil
}

func (r *FileRepository) UsedBytesByOwner(ctx context.Context) ([]model.OwnerUsage, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: "$owner_id"},
			{Key: "total", Value: bson.D{{Key: "$sum", Value: "$size"}}},
		}}},
	}

	cursor, err := r.coll.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}

	usage := []model.OwnerUsage{}
	if err := cursor.All(ctx, &usage); err != nil {
		return nil, err
	}
	return usage, nil
}

func (r *FileRepository) Delete(ctx context.Context, id string) error {
	res, err := r.coll.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *FileRepository) UpdateName(ctx context.Context, id, name string, updatedAt time.Time) error {
	res, err := r.coll.UpdateOne(ctx,
		bson.M{"_id": id},
		bson.M{"$set": bson.M{"name": name, "updated_at": updatedAt}},
	)
	if mongo.IsDuplicateKeyError(err) {
		return model.ErrFileExists
	}
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *FileRepository) UpdateContent(ctx context.Context, f *model.File, previousKey string) error {
	res, err := r.coll.UpdateOne(ctx,
		bson.M{"_id": f.ID, "object_key": previousKey},
		bson.M{"$set": bson.M{
			"content_type": f.ContentType,
			"size":         f.Size,
			"sha256":       f.SHA256,
			"object_key":   f.ObjectKey,
			"updated_at":   f.UpdatedAt,
		}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}
