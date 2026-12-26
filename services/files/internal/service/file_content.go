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

const objectCleanupTimeout = 10 * time.Second

func (s *FileService) ReplaceContent(ctx context.Context, ownerID, fileID string, content io.Reader) (*model.File, error) {
	file, err := s.findOwned(ctx, ownerID, fileID)
	if err != nil {
		return nil, err
	}

	data, contentType, err := readContent(file.Name, content)
	if err != nil {
		return nil, err
	}

	size := int64(len(data))
	if size > file.Size {
		if err := s.checkQuota(ctx, ownerID, size-file.Size); err != nil {
			return nil, err
		}
	}

	sum := sha256.Sum256(data)
	updated := *file
	updated.ContentType = contentType
	updated.Size = size
	updated.SHA256 = hex.EncodeToString(sum[:])
	updated.ObjectKey = "files/" + uuid.NewString()
	updated.UpdatedAt = time.Now().UTC()

	if err := s.objects.Put(ctx, updated.ObjectKey, bytes.NewReader(data), size, contentType); err != nil {
		return nil, err
	}
	if err := s.files.UpdateContent(ctx, &updated, file.ObjectKey); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			s.removeObject(ctx, updated.ObjectKey)
			return nil, model.ErrFileChanged
		}
		log.Printf("update of file %s failed, object %s is kept: %v", fileID, updated.ObjectKey, err)
		return nil, err
	}

	s.removeObject(ctx, file.ObjectKey)
	return &updated, nil
}

func (s *FileService) findOwned(ctx context.Context, ownerID, fileID string) (*model.File, error) {
	file, err := s.files.FindByID(ctx, fileID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, model.ErrFileNotFound
	}
	if err != nil {
		return nil, err
	}
	if file.OwnerID != ownerID {
		log.Printf("access denied: user %q, file %q", ownerID, fileID)
		return nil, model.ErrFileNotFound
	}
	return file, nil
}

func readContent(name string, r io.Reader) ([]byte, string, error) {
	data, err := readLimited(r, model.MaxFileSize)
	if err != nil {
		return nil, "", err
	}
	head := data
	if len(head) > model.SniffLength {
		head = head[:model.SniffLength]
	}
	contentType, err := model.ValidateFileContent(name, head)
	if err != nil {
		return nil, "", err
	}
	return data, contentType, nil
}

func (s *FileService) removeObject(ctx context.Context, key string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), objectCleanupTimeout)
	defer cancel()
	if err := s.objects.Delete(ctx, key); err != nil {
		log.Printf("could not delete object %s: %v", key, err)
	}
}
