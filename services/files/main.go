package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/config"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/handler"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/repository"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/service"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/storage"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/users"
)

func connectObjectStore(ctx context.Context) (*storage.S3Store, error) {
	accessKey := os.Getenv("OBJECT_STORE_ACCESS_KEY")
	secretKey := os.Getenv("OBJECT_STORE_SECRET_KEY")
	if accessKey == "" || secretKey == "" {
		log.Fatal("OBJECT_STORE_ACCESS_KEY and OBJECT_STORE_SECRET_KEY must be set")
	}
	useSSL, err := strconv.ParseBool(config.Getenv("OBJECT_STORE_USE_SSL", "false"))
	if err != nil {
		log.Fatalf("invalid OBJECT_STORE_USE_SSL: %v", err)
	}
	endpoint := config.Getenv("OBJECT_STORE_ENDPOINT", "localhost:9000")
	bucket := config.Getenv("OBJECT_STORE_BUCKET", "files")

	var lastErr error
	for attempt := 1; attempt <= 15; attempt++ {
		store, err := storage.NewS3Store(ctx, endpoint, accessKey, secretKey, bucket, useSSL)
		if err == nil {
			return store, nil
		}
		lastErr = err
		log.Printf("object store not ready (attempt %d): %v", attempt, err)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, lastErr
}

func main() {
	port := config.Getenv("PORT", "8082")
	mongoURI := config.Getenv("MONGO_URI", "mongodb://localhost:27017")
	mongoDB := config.Getenv("FILES_MONGO_DB", "files")

	usersURL := config.Getenv("USERS_SERVICE_URL", "http://localhost:8081")

	quotaTimeout, err := time.ParseDuration(config.Getenv("QUOTA_CHECK_TIMEOUT", "2s"))
	if err != nil || quotaTimeout <= 0 {
		log.Fatalf("invalid QUOTA_CHECK_TIMEOUT: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(mongoURI))
	if err != nil {
		log.Fatalf("mongo connect failed: %v", err)
	}
	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		log.Fatalf("mongo ping failed: %v", err)
	}
	db := client.Database(mongoDB)

	folderRepo, err := repository.NewFolderRepository(ctx, db)
	if err != nil {
		log.Fatalf("folder repository init failed: %v", err)
	}
	fileRepo, err := repository.NewFileRepository(ctx, db)
	if err != nil {
		log.Fatalf("file repository init failed: %v", err)
	}
	objectStore, err := connectObjectStore(ctx)
	if err != nil {
		log.Fatalf("object store init failed: %v", err)
	}

	folderService := service.NewFolderService(folderRepo).WithFiles(fileRepo)
	quotaClient := users.NewQuotaClient(usersURL, quotaTimeout)
	fileService := service.NewFileService(fileRepo, folderRepo, objectStore, quotaClient)
	folderService.WithFileDeleter(fileService)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "files"})
	})
	handler.NewFolderHandler(folderService).Register(mux)
	handler.NewFileHandler(fileService).Register(mux)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           httpx.LogInvalidInput(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("files service listening on :%s", port)
	log.Fatal(srv.ListenAndServe())
}
