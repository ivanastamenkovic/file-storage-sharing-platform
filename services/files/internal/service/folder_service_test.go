package service

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/repository"
)

type fakeStore struct {
	folders  map[string]*model.Folder
	failWith error
}

func newFakeStore() *fakeStore {
	return &fakeStore{folders: map[string]*model.Folder{}}
}

func (s *fakeStore) Create(ctx context.Context, f *model.Folder) error {
	if s.failWith != nil {
		return s.failWith
	}
	for _, existing := range s.folders {
		if existing.OwnerID == f.OwnerID && existing.ParentID == f.ParentID && existing.Name == f.Name {
			return model.ErrFolderExists
		}
	}
	s.folders[f.ID] = f
	return nil
}

func (s *fakeFileStore) UsedBytesByOwner(ctx context.Context) ([]model.OwnerUsage, error) {
	totals := map[string]int64{}
	for _, f := range s.files {
		totals[f.OwnerID] += f.Size
	}
	usage := []model.OwnerUsage{}
	for ownerID, total := range totals {
		usage = append(usage, model.OwnerUsage{UserID: ownerID, UsedBytes: total})
	}
	return usage, nil
}

func (s *fakeStore) FindByID(ctx context.Context, id string) (*model.Folder, error) {
	f, ok := s.folders[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return f, nil
}

func (s *fakeStore) ListByParent(ctx context.Context, ownerID, parentID string) ([]model.Folder, error) {
	if s.failWith != nil {
		return nil, s.failWith
	}
	result := []model.Folder{}
	for _, f := range s.folders {
		if f.OwnerID == ownerID && f.ParentID == parentID {
			result = append(result, *f)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

func mustCreate(t *testing.T, svc *FolderService, owner, parent, name string) *model.Folder {
	t.Helper()
	f, err := svc.CreateFolder(context.Background(), owner, parent, name)
	if err != nil {
		t.Fatalf("CreateFolder(%q, %q, %q) failed: %v", owner, parent, name, err)
	}
	return f
}

func TestCreateFolderInRoot(t *testing.T) {
	svc := NewFolderService(newFakeStore())

	f := mustCreate(t, svc, "user-1", "", "  Slike  ")

	if f.ID == "" {
		t.Error("expected ID to be set")
	}
	if f.Name != "Slike" {
		t.Errorf("expected trimmed name, got %q", f.Name)
	}
	if f.OwnerID != "user-1" || f.ParentID != "" {
		t.Errorf("unexpected owner or parent: %+v", f)
	}
	if f.CreatedAt.IsZero() || !f.CreatedAt.Equal(f.UpdatedAt) {
		t.Errorf("unexpected timestamps: %+v", f)
	}
}

func TestCreateFolderInSubfolderAndDeepHierarchy(t *testing.T) {
	svc := NewFolderService(newFakeStore())

	parent := ""
	for i, name := range []string{"A", "B", "C", "D", "E"} {
		f := mustCreate(t, svc, "user-1", parent, name)
		if f.ParentID != parent {
			t.Fatalf("level %d: expected parent %q, got %q", i, parent, f.ParentID)
		}
		parent = f.ID
	}
}

func TestCreateFolderInForeignParentIsNotFound(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	parent := mustCreate(t, svc, "user-1", "", "Slike")

	_, err := svc.CreateFolder(context.Background(), "user-2", parent.ID, "Test")

	if !errors.Is(err, model.ErrParentNotFound) {
		t.Fatalf("expected ErrParentNotFound, got %v", err)
	}
}

func TestCreateFolderInMissingParentIsNotFound(t *testing.T) {
	svc := NewFolderService(newFakeStore())

	_, err := svc.CreateFolder(context.Background(), "user-1", "does-not-exist", "Test")

	if !errors.Is(err, model.ErrParentNotFound) {
		t.Fatalf("expected ErrParentNotFound, got %v", err)
	}
}

func TestCreateFolderDuplicateNameInSameParent(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	mustCreate(t, svc, "user-1", "", "Slike")

	_, err := svc.CreateFolder(context.Background(), "user-1", "", "Slike")

	if !errors.Is(err, model.ErrFolderExists) {
		t.Fatalf("expected ErrFolderExists, got %v", err)
	}
}

func TestCreateFolderSameNameInDifferentParentsAndOwners(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	a := mustCreate(t, svc, "user-1", "", "A")

	mustCreate(t, svc, "user-1", "", "Slike")
	mustCreate(t, svc, "user-1", a.ID, "Slike")
	mustCreate(t, svc, "user-2", "", "Slike")
}

func TestCreateFolderInvalidNameDoesNotTouchStore(t *testing.T) {
	store := newFakeStore()
	svc := NewFolderService(store)

	_, err := svc.CreateFolder(context.Background(), "user-1", "", "a/b")

	var appErr *model.AppError
	if !errors.As(err, &appErr) || appErr.Code != "INVALID_FOLDER_NAME" {
		t.Fatalf("expected INVALID_FOLDER_NAME, got %v", err)
	}
	if len(store.folders) != 0 {
		t.Error("store must not be touched when the name is invalid")
	}
}

func TestCreateFolderPropagatesStoreError(t *testing.T) {
	store := newFakeStore()
	store.failWith = errors.New("db down")
	svc := NewFolderService(store)

	_, err := svc.CreateFolder(context.Background(), "user-1", "", "Slike")

	if err == nil || err.Error() != "db down" {
		t.Fatalf("expected store error to be propagated, got %v", err)
	}
}

func TestListContentInRoot(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	mustCreate(t, svc, "user-1", "", "B")
	mustCreate(t, svc, "user-1", "", "A")
	mustCreate(t, svc, "user-2", "", "Tudji")

	content, err := svc.ListContent(context.Background(), "user-1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if content.Folder != nil {
		t.Error("root has no current folder")
	}
	if len(content.Folders) != 2 || content.Folders[0].Name != "A" || content.Folders[1].Name != "B" {
		t.Errorf("expected only own folders A and B, got %+v", content.Folders)
	}
	if content.Files == nil || len(content.Files) != 0 {
		t.Errorf("expected empty, non-nil files, got %#v", content.Files)
	}
}

func TestListContentInSubfolderReturnsOnlyDirectChildren(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	parent := mustCreate(t, svc, "user-1", "", "P")
	child := mustCreate(t, svc, "user-1", parent.ID, "Child")
	mustCreate(t, svc, "user-1", child.ID, "Grandchild")
	mustCreate(t, svc, "user-1", "", "Other")

	content, err := svc.ListContent(context.Background(), "user-1", parent.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if content.Folder == nil || content.Folder.ID != parent.ID {
		t.Errorf("expected current folder %q, got %+v", parent.ID, content.Folder)
	}
	if len(content.Folders) != 1 || content.Folders[0].Name != "Child" {
		t.Errorf("expected only direct child, got %+v", content.Folders)
	}
}

func TestListContentForeignFolderIsNotFound(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	folder := mustCreate(t, svc, "user-1", "", "Slike")

	_, err := svc.ListContent(context.Background(), "user-2", folder.ID)

	if !errors.Is(err, model.ErrFolderNotFound) {
		t.Fatalf("expected ErrFolderNotFound, got %v", err)
	}
}

func TestListContentMissingFolderIsNotFound(t *testing.T) {
	svc := NewFolderService(newFakeStore())

	_, err := svc.ListContent(context.Background(), "user-1", "does-not-exist")

	if !errors.Is(err, model.ErrFolderNotFound) {
		t.Fatalf("expected ErrFolderNotFound, got %v", err)
	}
}

func TestListContentPropagatesStoreError(t *testing.T) {
	store := newFakeStore()
	store.failWith = errors.New("db down")
	svc := NewFolderService(store)

	_, err := svc.ListContent(context.Background(), "user-1", "")

	if err == nil || err.Error() != "db down" {
		t.Fatalf("expected store error to be propagated, got %v", err)
	}
}
func (s *fakeStore) UpdateName(ctx context.Context, id, name string, updatedAt time.Time) error {
	if s.failWith != nil {
		return s.failWith
	}
	target, ok := s.folders[id]
	if !ok {
		return repository.ErrNotFound
	}
	for _, other := range s.folders {
		if other.ID != id && other.OwnerID == target.OwnerID && other.ParentID == target.ParentID && other.Name == name {
			return model.ErrFolderExists
		}
	}
	target.Name = name
	target.UpdatedAt = updatedAt
	return nil
}

func TestRenameFolder(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	f := mustCreate(t, svc, "user-1", "", "Stari")

	got, err := svc.RenameFolder(context.Background(), "user-1", f.ID, "  Novi  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != f.ID || got.Name != "Novi" {
		t.Errorf("unexpected folder: %+v", got)
	}
	if got.UpdatedAt.Before(got.CreatedAt) {
		t.Errorf("updatedAt must not be before createdAt: %+v", got)
	}
}

func TestRenameFolderToSameNameIsNoOp(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	f := mustCreate(t, svc, "user-1", "", "Slike")

	got, err := svc.RenameFolder(context.Background(), "user-1", f.ID, "Slike")
	if err != nil || got.Name != "Slike" {
		t.Fatalf("expected no-op rename, got %v, %+v", err, got)
	}
}

func TestRenameFolderToExistingSiblingNameIsConflict(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	mustCreate(t, svc, "user-1", "", "A")
	b := mustCreate(t, svc, "user-1", "", "B")

	_, err := svc.RenameFolder(context.Background(), "user-1", b.ID, "A")

	if !errors.Is(err, model.ErrFolderExists) {
		t.Fatalf("expected ErrFolderExists, got %v", err)
	}
}

func TestRenameFolderToNameUsedInOtherParentIsAllowed(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	a := mustCreate(t, svc, "user-1", "", "A")
	mustCreate(t, svc, "user-1", "", "Slike")
	inner := mustCreate(t, svc, "user-1", a.ID, "Drugo")

	if _, err := svc.RenameFolder(context.Background(), "user-1", inner.ID, "Slike"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRenameForeignOrMissingFolderIsNotFound(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	f := mustCreate(t, svc, "user-1", "", "Slike")

	_, err := svc.RenameFolder(context.Background(), "user-2", f.ID, "Hack")
	if !errors.Is(err, model.ErrFolderNotFound) {
		t.Fatalf("foreign folder: expected ErrFolderNotFound, got %v", err)
	}

	_, err = svc.RenameFolder(context.Background(), "user-1", "does-not-exist", "X")
	if !errors.Is(err, model.ErrFolderNotFound) {
		t.Fatalf("missing folder: expected ErrFolderNotFound, got %v", err)
	}
}

func TestRenameFolderInvalidName(t *testing.T) {
	svc := NewFolderService(newFakeStore())
	f := mustCreate(t, svc, "user-1", "", "Slike")

	_, err := svc.RenameFolder(context.Background(), "user-1", f.ID, "a/b")

	var appErr *model.AppError
	if !errors.As(err, &appErr) || appErr.Code != "INVALID_FOLDER_NAME" {
		t.Fatalf("expected INVALID_FOLDER_NAME, got %v", err)
	}
}

func (s *fakeStore) Delete(ctx context.Context, id string) error {
	if _, ok := s.folders[id]; !ok {
		return repository.ErrNotFound
	}
	delete(s.folders, id)
	return nil
}

func TestDownloadRejectsDamagedFile(t *testing.T) {
	tests := map[string][]byte{
		"one byte changed": []byte("zdravO"),
		"cut off":          []byte("zdrav"),
		"extra byte":       []byte("zdravo!"),
		"empty":            {},
	}
	for name, stored := range tests {
		t.Run(name, func(t *testing.T) {
			fx := newFileFixture()
			file, err := fx.upload("user-1", "", "beleska.txt", []byte("zdravo"))
			if err != nil {
				t.Fatalf("upload: %v", err)
			}
			fx.objects.data[file.ObjectKey] = stored
			out := captureLog(t)

			_, content, err := fx.svc.Download(context.Background(), "user-1", file.ID)

			if err != model.ErrFileCorrupted || content != nil {
				t.Fatalf("got content %v and error %v, want ErrFileCorrupted", content, err)
			}
			want := `user_id="user-1" file_id=` + file.ID
			if got := out.String(); !strings.Contains(got, "event=file_integrity_failed") || !strings.Contains(got, want) {
				t.Errorf("unexpected log: %q", got)
			}
		})
	}
}
