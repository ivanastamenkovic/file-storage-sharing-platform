package model

import "time"

type File struct {
	ID          string    `bson:"_id" json:"id"`
	OwnerID     string    `bson:"owner_id" json:"ownerId"`
	ParentID    string    `bson:"parent_id" json:"parentId"`
	Name        string    `bson:"name" json:"name"`
	ContentType string    `bson:"content_type" json:"contentType"`
	Size        int64     `bson:"size" json:"size"`
	SHA256      string    `bson:"sha256" json:"sha256"`
	ObjectKey   string    `bson:"object_key" json:"-"`
	CreatedAt   time.Time `bson:"created_at" json:"createdAt"`
	UpdatedAt   time.Time `bson:"updated_at" json:"updatedAt"`
}

type OwnerUsage struct {
	UserID    string `bson:"_id" json:"userId"`
	UsedBytes int64  `bson:"total" json:"usedBytes"`
}
