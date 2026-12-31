package repository

import (
	"context"
	"log"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func ConnectMongo(uri string) *mongo.Client {
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		log.Fatalf("invalid mongo configuration: %v", err)
	}

	const maxAttempts = 30
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = client.Ping(ctx, nil)
		cancel()
		if err == nil {
			log.Printf("connected to mongo (attempt %d)", attempt)
			return client
		}
		log.Printf("mongo not ready (attempt %d/%d): %v", attempt, maxAttempts, err)
		time.Sleep(3 * time.Second)
	}
	log.Fatal("could not connect to mongo")
	return nil
}
