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

const foldersCollection = "folders"

var ErrNotFound = errors.New("not found")

type FolderRepository struct {
	coll *mongo.Collection
}

func NewFolderRepository(ctx context.Context, db *mongo.Database) (*FolderRepository, error) {
	coll := db.Collection(foldersCollection)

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

	return &FolderRepository{coll: coll}, nil
}

func (r *FolderRepository) Create(ctx context.Context, f *model.Folder) error {
	_, err := r.coll.InsertOne(ctx, f)
	if mongo.IsDuplicateKeyError(err) {
		return model.ErrFolderExists
	}
	return err
}

func (r *FolderRepository) FindByID(ctx context.Context, id string) (*model.Folder, error) {
	var f model.Folder
	err := r.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&f)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *FolderRepository) ListByParent(ctx context.Context, ownerID, parentID string) ([]model.Folder, error) {
	cur, err := r.coll.Find(ctx,
		bson.M{"owner_id": ownerID, "parent_id": parentID},
		options.Find().SetSort(bson.D{{Key: "name", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}

	folders := []model.Folder{}
	if err := cur.All(ctx, &folders); err != nil {
		return nil, err
	}
	return folders, nil
}

func (r *FolderRepository) UpdateName(ctx context.Context, id, name string, updatedAt time.Time) error {
	res, err := r.coll.UpdateOne(ctx,
		bson.M{"_id": id},
		bson.M{"$set": bson.M{"name": name, "updated_at": updatedAt}},
	)
	if mongo.IsDuplicateKeyError(err) {
		return model.ErrFolderExists
	}
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *FolderRepository) Delete(ctx context.Context, id string) error {
	res, err := r.coll.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}
