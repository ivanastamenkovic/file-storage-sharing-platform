package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/repository"
)

type FileStore interface {
	Create(ctx context.Context, f *model.File) error
	UsedBytes(ctx context.Context, ownerID string) (int64, error)
	UsedBytesByOwner(ctx context.Context) ([]model.OwnerUsage, error)
	FindByID(ctx context.Context, id string) (*model.File, error)
	UpdateName(ctx context.Context, id, name string, updatedAt time.Time) error
	UpdateContent(ctx context.Context, f *model.File, previousKey string) error
	Delete(ctx context.Context, id string) error
}

type FolderLookup interface {
	FindByID(ctx context.Context, id string) (*model.Folder, error)
}

type ObjectStore interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

type QuotaProvider interface {
	QuotaBytes(ctx context.Context, userID string) (int64, error)
}

type FileService struct {
	files   FileStore
	folders FolderLookup
	objects ObjectStore
	quota   QuotaProvider
}

type StorageUsage struct {
	QuotaBytes int64 `json:"quotaBytes"`
	UsedBytes  int64 `json:"usedBytes"`
}

func NewFileService(files FileStore, folders FolderLookup, objects ObjectStore, quota QuotaProvider) *FileService {
	return &FileService{files: files, folders: folders, objects: objects, quota: quota}
}

func (s *FileService) Upload(ctx context.Context, ownerID, parentID, name string, content io.Reader) (*model.File, error) {
	name, err := model.ValidateFileName(name)
	if err != nil {
		return nil, err
	}

	if err := s.checkFolder(ctx, ownerID, parentID); err != nil {
		return nil, err
	}

	data, contentType, err := readContent(name, content)
	if err != nil {
		return nil, err
	}

	size := int64(len(data))
	if err := s.checkQuota(ctx, ownerID, size); err != nil {
		return nil, err
	}

	sum := sha256.Sum256(data)
	id := uuid.NewString()
	key := "files/" + id
	now := time.Now().UTC()

	file := &model.File{
		ID:          id,
		OwnerID:     ownerID,
		ParentID:    parentID,
		Name:        name,
		ContentType: contentType,
		Size:        size,
		SHA256:      hex.EncodeToString(sum[:]),
		ObjectKey:   key,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.objects.Put(ctx, key, bytes.NewReader(data), size, contentType); err != nil {
		return nil, err
	}
	if err := s.files.Create(ctx, file); err != nil {
		s.removeObject(ctx, key)
		return nil, err
	}

	return file, nil
}

func (s *FileService) checkFolder(ctx context.Context, ownerID, parentID string) error {
	if parentID == "" {
		return nil
	}
	folder, err := s.folders.FindByID(ctx, parentID)
	if errors.Is(err, repository.ErrNotFound) {
		return model.ErrParentNotFound
	}
	if err != nil {
		return err
	}
	if folder.OwnerID != ownerID {
		logAccessDenied(ownerID, "upload", "folder", parentID)
		return model.ErrParentNotFound
	}
	return nil
}

func (s *FileService) Usage(ctx context.Context, ownerID string) (*StorageUsage, error) {
	quota, err := s.quota.QuotaBytes(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	used, err := s.files.UsedBytes(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return &StorageUsage{QuotaBytes: quota, UsedBytes: used}, nil
}

func (s *FileService) UsageByOwner(ctx context.Context) ([]model.OwnerUsage, error) {
	return s.files.UsedBytesByOwner(ctx)
}

func (s *FileService) checkQuota(ctx context.Context, ownerID string, size int64) error {
	usage, err := s.Usage(ctx, ownerID)
	if err != nil {
		return err
	}
	if usage.UsedBytes+size > usage.QuotaBytes {
		return model.ErrQuotaExceeded
	}
	return nil
}

func readLimited(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, model.ErrFileTooLarge
	}
	return data, nil
}

func (s *FileService) findAccessible(ctx context.Context, userID, fileID string) (*model.File, error) {
	file, err := s.files.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, model.ErrFileNotFound
	}
	if err != nil {
		return nil, err
	}
	if file.OwnerID != userID {
		logAccessDenied(userID, "download", "file", fileID)
		return nil, model.ErrFileNotFound
	}
	return file, nil
}

func (s *FileService) Download(ctx context.Context, userID, fileID string) (*model.File, io.ReadCloser, error) {
	file, err := s.findAccessible(ctx, userID, fileID)
	if err != nil {
		return nil, nil, err
	}
	content, err := s.objects.Get(ctx, file.ObjectKey)
	if err != nil {
		log.Printf("could not read object %s of file %s: %v", file.ObjectKey, fileID, err)
		return nil, nil, err
	}
	defer func() { _ = content.Close() }()

	data, err := readVerified(content, file)
	if errors.Is(err, model.ErrFileCorrupted) {
		log.Printf("event=file_integrity_failed at=%s user_id=%q file_id=%s object_key=%s",
			time.Now().UTC().Format(time.RFC3339), userID, file.ID, file.ObjectKey)
		return nil, nil, err
	}
	if err != nil {
		log.Printf("could not read object %s of file %s: %v", file.ObjectKey, fileID, err)
		return nil, nil, err
	}
	return file, io.NopCloser(bytes.NewReader(data)), nil
}

func readVerified(content io.Reader, file *model.File) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(content, file.Size+1))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != file.SHA256 {
		return nil, model.ErrFileCorrupted
	}
	return data, nil
}

func (s *FileService) Rename(ctx context.Context, ownerID, fileID, name string) (*model.File, error) {
	name, err := model.ValidateFileName(name)
	if err != nil {
		return nil, err
	}
	file, err := s.files.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, model.ErrFileNotFound
	}
	if err != nil {
		return nil, err
	}
	if file.OwnerID != ownerID {
		logAccessDenied(ownerID, "rename", "file", fileID)
		return nil, model.ErrFileNotFound
	}
	if file.Name == name {
		return file, nil
	}
	if err := model.ValidateFileExtension(name, file.ContentType); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if err := s.files.UpdateName(ctx, fileID, name, now); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, model.ErrFileNotFound
		}
		return nil, err
	}
	updated := *file
	updated.Name, updated.UpdatedAt = name, now
	return &updated, nil
}

func (s *FileService) Delete(ctx context.Context, ownerID, fileID string) error {
	file, err := s.files.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return model.ErrFileNotFound
	}
	if err != nil {
		return err
	}
	if file.OwnerID != ownerID {
		logAccessDenied(ownerID, "delete", "file", fileID)
		return model.ErrFileNotFound
	}

	if err := s.files.Delete(ctx, fileID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.ErrFileNotFound
		}
		return err
	}

	if err := s.objects.Delete(ctx, file.ObjectKey); err != nil {
		log.Printf("could not delete object %s of file %s: %v", file.ObjectKey, fileID, err)
	}
	return nil
}
