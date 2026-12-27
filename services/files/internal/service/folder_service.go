package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/repository"
)

type FolderStore interface {
	Create(ctx context.Context, f *model.Folder) error
	FindByID(ctx context.Context, id string) (*model.Folder, error)
	ListByParent(ctx context.Context, ownerID, parentID string) ([]model.Folder, error)
	UpdateName(ctx context.Context, id, name string, updatedAt time.Time) error
	Delete(ctx context.Context, id string) error
}

// FileLister lists the files of one folder.
type FileLister interface {
	ListByParent(ctx context.Context, ownerID, parentID string) ([]model.File, error)
}

type FolderService struct {
	store   FolderStore
	files   FileLister
	deleter FileDeleter
}

type FolderContent struct {
	Folder  *model.Folder  `json:"folder"`
	Folders []model.Folder `json:"folders"`
	Files   []model.File   `json:"files"`
}

func NewFolderService(store FolderStore) *FolderService {
	return &FolderService{store: store}
}

// WithFiles makes folder listings include the files of the folder.
func (s *FolderService) WithFiles(files FileLister) *FolderService {
	s.files = files
	return s
}

func (s *FolderService) CreateFolder(ctx context.Context, ownerID, parentID, name string) (*model.Folder, error) {
	name, err := model.ValidateFolderName(name)
	if err != nil {
		return nil, err
	}

	if parentID != "" {
		parent, err := s.store.FindByID(ctx, parentID)
		if errors.Is(err, repository.ErrNotFound) {
			return nil, model.ErrParentNotFound
		}
		if err != nil {
			return nil, err
		}

		if parent.OwnerID != ownerID {
			logAccessDenied(ownerID, "create_subfolder", "folder", parentID)
			return nil, model.ErrParentNotFound
		}
	}

	now := time.Now().UTC()
	folder := &model.Folder{
		ID:        uuid.NewString(),
		OwnerID:   ownerID,
		ParentID:  parentID,
		Name:      name,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.store.Create(ctx, folder); err != nil {
		return nil, err
	}
	return folder, nil
}

func (s *FolderService) ListContent(ctx context.Context, ownerID, folderID string) (*FolderContent, error) {
	var current *model.Folder
	if folderID != "" {
		f, err := s.store.FindByID(ctx, folderID)
		if errors.Is(err, repository.ErrNotFound) {
			return nil, model.ErrFolderNotFound
		}
		if err != nil {
			return nil, err
		}
		if f.OwnerID != ownerID {
			logAccessDenied(ownerID, "open", "folder", folderID)
			return nil, model.ErrFolderNotFound
		}
		current = f
	}

	folders, err := s.store.ListByParent(ctx, ownerID, folderID)
	if err != nil {
		return nil, err
	}

	files := []model.File{}
	if s.files != nil {
		files, err = s.files.ListByParent(ctx, ownerID, folderID)
		if err != nil {
			return nil, err
		}
	}

	return &FolderContent{Folder: current, Folders: folders, Files: files}, nil
}

func (s *FolderService) RenameFolder(ctx context.Context, ownerID, folderID, name string) (*model.Folder, error) {
	name, err := model.ValidateFolderName(name)
	if err != nil {
		return nil, err
	}

	folder, err := s.store.FindByID(ctx, folderID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, model.ErrFolderNotFound
	}
	if err != nil {
		return nil, err
	}
	if folder.OwnerID != ownerID {
		logAccessDenied(ownerID, "rename", "folder", folderID)
		return nil, model.ErrFolderNotFound
	}

	if folder.Name == name {
		return folder, nil
	}

	now := time.Now().UTC()
	if err := s.store.UpdateName(ctx, folderID, name, now); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, model.ErrFolderNotFound
		}
		return nil, err
	}

	updated := *folder
	updated.Name = name
	updated.UpdatedAt = now
	return &updated, nil
}

type FileDeleter interface {
	Delete(ctx context.Context, ownerID, fileID string) error
}

func (s *FolderService) WithFileDeleter(d FileDeleter) *FolderService {
	s.deleter = d
	return s
}

func (s *FolderService) DeleteFolder(ctx context.Context, ownerID, folderID string) error {
	folder, err := s.store.FindByID(ctx, folderID)
	if errors.Is(err, repository.ErrNotFound) {
		return model.ErrFolderNotFound
	}
	if err != nil {
		return err
	}
	if folder.OwnerID != ownerID {
		logAccessDenied(ownerID, "delete", "folder", folderID)
		return model.ErrFolderNotFound
	}
	return s.deleteTree(ctx, ownerID, folderID)
}

func (s *FolderService) deleteTree(ctx context.Context, ownerID, folderID string) error {
	files, err := s.files.ListByParent(ctx, ownerID, folderID)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := s.deleter.Delete(ctx, ownerID, f.ID); err != nil {
			return err
		}
	}
	children, err := s.store.ListByParent(ctx, ownerID, folderID)
	if err != nil {
		return err
	}
	for _, c := range children {
		if err := s.deleteTree(ctx, ownerID, c.ID); err != nil {
			return err
		}
	}
	return s.store.Delete(ctx, folderID)
}
