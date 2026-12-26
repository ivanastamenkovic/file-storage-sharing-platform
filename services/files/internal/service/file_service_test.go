package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"sort"
	"testing"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/repository"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/storage"
)

type fakeFileStore struct {
	files map[string]*model.File
}

func newFakeFileStore() *fakeFileStore {
	return &fakeFileStore{files: map[string]*model.File{}}
}

func (s *fakeFileStore) Create(ctx context.Context, f *model.File) error {
	for _, existing := range s.files {
		if existing.OwnerID == f.OwnerID && existing.ParentID == f.ParentID && existing.Name == f.Name {
			return model.ErrFileExists
		}
	}
	s.files[f.ID] = f
	return nil
}

func (s *fakeFileStore) UsedBytes(ctx context.Context, ownerID string) (int64, error) {
	var total int64
	for _, f := range s.files {
		if f.OwnerID == ownerID {
			total += f.Size
		}
	}
	return total, nil
}
func (s *fakeFileStore) FindByID(ctx context.Context, id string) (*model.File, error) {
	f, ok := s.files[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return f, nil
}

func (s *fakeFileStore) Delete(ctx context.Context, id string) error {
	if _, ok := s.files[id]; !ok {
		return repository.ErrNotFound
	}
	delete(s.files, id)
	return nil
}

type fakeObjects struct {
	data   map[string][]byte
	putErr error
}

func newFakeObjects() *fakeObjects {
	return &fakeObjects{data: map[string][]byte{}}
}

func (o *fakeObjects) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	if o.putErr != nil {
		return o.putErr
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	o.data[key] = b
	return nil
}

func (o *fakeObjects) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	b, ok := o.data[key]
	if !ok {
		return nil, storage.ErrObjectNotFound
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func (o *fakeObjects) Delete(ctx context.Context, key string) error {
	delete(o.data, key)
	return nil
}

type fakeQuota struct {
	limit int64
	err   error
}

func (q *fakeQuota) QuotaBytes(ctx context.Context, userID string) (int64, error) {
	return q.limit, q.err
}

type fileFixture struct {
	svc     *FileService
	folders *FolderService
	files   *fakeFileStore
	objects *fakeObjects
	quota   *fakeQuota
}

func newFileFixture() *fileFixture {
	folderStore := newFakeStore()
	f := &fileFixture{
		folders: NewFolderService(folderStore),
		files:   newFakeFileStore(),
		objects: newFakeObjects(),
		quota:   &fakeQuota{limit: 1 << 30},
	}
	f.svc = NewFileService(f.files, folderStore, f.objects, f.quota)
	return f
}

func (f *fileFixture) upload(owner, parent, name string, data []byte) (*model.File, error) {
	return f.svc.Upload(context.Background(), owner, parent, name, bytes.NewReader(data))
}

var pngData = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR-some-image-bytes")

func TestUploadToRoot(t *testing.T) {
	fx := newFileFixture()

	file, err := fx.upload("user-1", "", "  slika.png ", pngData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sum := sha256.Sum256(pngData)
	if file.Name != "slika.png" || file.ContentType != "image/png" || file.OwnerID != "user-1" || file.ParentID != "" {
		t.Errorf("unexpected metadata: %+v", file)
	}
	if file.Size != int64(len(pngData)) || file.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("unexpected size or checksum: %+v", file)
	}
	if file.ID == "" || file.ObjectKey == "" || file.CreatedAt.IsZero() || !file.CreatedAt.Equal(file.UpdatedAt) {
		t.Errorf("unexpected id, key or timestamps: %+v", file)
	}
	if !bytes.Equal(fx.objects.data[file.ObjectKey], pngData) {
		t.Error("stored content does not match the uploaded content")
	}
}

func TestUploadIntoOwnFolder(t *testing.T) {
	fx := newFileFixture()
	folder := mustCreate(t, fx.folders, "user-1", "", "Slike")

	file, err := fx.upload("user-1", folder.ID, "a.png", pngData)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if file.ParentID != folder.ID {
		t.Errorf("expected parent %q, got %q", folder.ID, file.ParentID)
	}
}

func TestUploadIntoForeignOrMissingFolder(t *testing.T) {
	fx := newFileFixture()
	folder := mustCreate(t, fx.folders, "user-1", "", "Slike")

	if _, err := fx.upload("user-2", folder.ID, "a.png", pngData); !errors.Is(err, model.ErrParentNotFound) {
		t.Errorf("foreign folder: expected ErrParentNotFound, got %v", err)
	}
	if _, err := fx.upload("user-1", "does-not-exist", "a.png", pngData); !errors.Is(err, model.ErrParentNotFound) {
		t.Errorf("missing folder: expected ErrParentNotFound, got %v", err)
	}
	if len(fx.objects.data) != 0 || len(fx.files.files) != 0 {
		t.Error("nothing must be stored when the folder is not valid")
	}
}

func TestUploadDuplicateNameRemovesOrphanedObject(t *testing.T) {
	fx := newFileFixture()
	if _, err := fx.upload("user-1", "", "a.png", pngData); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err := fx.upload("user-1", "", "a.png", pngData)

	if !errors.Is(err, model.ErrFileExists) {
		t.Fatalf("expected ErrFileExists, got %v", err)
	}
	if len(fx.objects.data) != 1 {
		t.Errorf("expected exactly one stored object, got %d", len(fx.objects.data))
	}
}

func TestUploadSameNameInDifferentFoldersIsAllowed(t *testing.T) {
	fx := newFileFixture()
	folder := mustCreate(t, fx.folders, "user-1", "", "Slike")

	if _, err := fx.upload("user-1", "", "a.png", pngData); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := fx.upload("user-1", folder.ID, "a.png", pngData); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUploadTooLarge(t *testing.T) {
	fx := newFileFixture()
	data := bytes.Repeat([]byte("a"), int(model.MaxFileSize)+1)

	_, err := fx.upload("user-1", "", "big.txt", data)

	if !errors.Is(err, model.ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}
	if len(fx.objects.data) != 0 {
		t.Error("nothing must be stored")
	}
}

func TestUploadExactlyMaxSizeIsAllowed(t *testing.T) {
	fx := newFileFixture()
	data := bytes.Repeat([]byte("a"), int(model.MaxFileSize))

	if _, err := fx.upload("user-1", "", "max.txt", data); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUploadRejectsDisallowedContent(t *testing.T) {
	fx := newFileFixture()

	if _, err := fx.upload("user-1", "", "a.txt", pngData); !errors.Is(err, model.ErrUnsupportedFileType) {
		t.Errorf("png named .txt: expected ErrUnsupportedFileType, got %v", err)
	}
	if _, err := fx.upload("user-1", "", "a.txt", []byte("<html><body>x</body></html>")); !errors.Is(err, model.ErrUnsupportedFileType) {
		t.Errorf("html named .txt: expected ErrUnsupportedFileType, got %v", err)
	}
	if len(fx.objects.data) != 0 {
		t.Error("nothing must be stored")
	}
}

func TestUploadInvalidName(t *testing.T) {
	fx := newFileFixture()

	_, err := fx.upload("user-1", "", "a/b.png", pngData)

	var appErr *model.AppError
	if !errors.As(err, &appErr) || appErr.Code != "INVALID_FILE_NAME" {
		t.Fatalf("expected INVALID_FILE_NAME, got %v", err)
	}
}

func TestUploadRespectsQuota(t *testing.T) {
	fx := newFileFixture()
	text := []byte("hello world") // 11 bytes
	fx.quota.limit = 11

	if _, err := fx.upload("user-1", "", "a.txt", text); err != nil {
		t.Fatalf("a file exactly filling the quota must be accepted: %v", err)
	}
	if _, err := fx.upload("user-1", "", "b.txt", []byte("x")); !errors.Is(err, model.ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded, got %v", err)
	}
	if len(fx.files.files) != 1 || len(fx.objects.data) != 1 {
		t.Error("the rejected file must not be stored")
	}
	// another user has their own quota usage
	if _, err := fx.upload("user-2", "", "a.txt", text); err != nil {
		t.Fatalf("other users must not be affected: %v", err)
	}
}

func TestUploadPropagatesQuotaProviderError(t *testing.T) {
	fx := newFileFixture()
	fx.quota.err = errors.New("users service down")

	_, err := fx.upload("user-1", "", "a.png", pngData)

	if err == nil || err.Error() != "users service down" {
		t.Fatalf("expected quota error to be propagated, got %v", err)
	}
	if len(fx.objects.data) != 0 {
		t.Error("nothing must be stored")
	}
}

func TestUploadObjectStoreFailureStoresNoMetadata(t *testing.T) {
	fx := newFileFixture()
	fx.objects.putErr = errors.New("object store down")

	_, err := fx.upload("user-1", "", "a.png", pngData)

	if err == nil || err.Error() != "object store down" {
		t.Fatalf("expected object store error, got %v", err)
	}
	if len(fx.files.files) != 0 {
		t.Error("no metadata must be stored when the content could not be saved")
	}
}

func (s *fakeFileStore) ListByParent(ctx context.Context, ownerID, parentID string) ([]model.File, error) {
	result := []model.File{}
	for _, f := range s.files {
		if f.OwnerID == ownerID && f.ParentID == parentID {
			result = append(result, *f)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

func TestListContentIncludesOnlyOwnFilesOfThatFolder(t *testing.T) {
	fx := newFileFixture()
	folder := mustCreate(t, fx.folders, "user-1", "", "Slike")
	fx.folders.WithFiles(fx.files)

	for _, u := range []struct{ owner, parent, name string }{
		{"user-1", "", "b.png"},
		{"user-1", folder.ID, "a.png"},
		{"user-2", "", "tudji.png"},
	} {
		if _, err := fx.upload(u.owner, u.parent, u.name, pngData); err != nil {
			t.Fatalf("upload %s: %v", u.name, err)
		}
	}

	root, err := fx.folders.ListContent(context.Background(), "user-1", "")
	if err != nil || len(root.Files) != 1 || root.Files[0].Name != "b.png" {
		t.Fatalf("root: expected only b.png, got %+v, %v", root, err)
	}

	inside, err := fx.folders.ListContent(context.Background(), "user-1", folder.ID)
	if err != nil || len(inside.Files) != 1 || inside.Files[0].Name != "a.png" {
		t.Fatalf("folder: expected only a.png, got %+v, %v", inside, err)
	}
}

func (s *fakeFileStore) UpdateName(ctx context.Context, id, name string, updatedAt time.Time) error {
	f, ok := s.files[id]
	if !ok {
		return repository.ErrNotFound
	}
	for _, other := range s.files {
		if other.ID != id && other.OwnerID == f.OwnerID && other.ParentID == f.ParentID && other.Name == name {
			return model.ErrFileExists
		}
	}
	f.Name = name
	f.UpdatedAt = updatedAt
	return nil
}

func TestDownloadOwnFile(t *testing.T) {
	fx := newFileFixture()
	uploaded, err := fx.upload("user-1", "", "beleska.txt", []byte("zdravo"))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	file, content, err := fx.svc.Download(context.Background(), "user-1", uploaded.ID)
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	defer content.Close()

	data, err := io.ReadAll(content)
	if err != nil || string(data) != "zdravo" || file.Name != "beleska.txt" {
		t.Fatalf("unexpected result: %q, %q, %v", file.Name, data, err)
	}
}

func TestDownloadForeignFileIsNotFound(t *testing.T) {
	fx := newFileFixture()
	uploaded, err := fx.upload("user-1", "", "tajna.txt", []byte("tajna"))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	_, _, err = fx.svc.Download(context.Background(), "user-2", uploaded.ID)
	if err != model.ErrFileNotFound {
		t.Fatalf("got %v, want ErrFileNotFound", err)
	}
}

func TestDownloadWithMissingObjectFails(t *testing.T) {
	fx := newFileFixture()
	uploaded, err := fx.upload("user-1", "", "beleska.txt", []byte("zdravo"))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	delete(fx.objects.data, uploaded.ObjectKey)

	if _, _, err := fx.svc.Download(context.Background(), "user-1", uploaded.ID); err == nil {
		t.Fatal("expected an error")
	}
}

func TestDeleteRemovesMetadataContentAndFreesQuota(t *testing.T) {
	fx := newFileFixture()
	ctx := context.Background()

	file, err := fx.upload("user-1", "", "beleska.txt", []byte("zdravo"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := fx.svc.Delete(ctx, "user-1", file.ID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, ok := fx.files.files[file.ID]; ok {
		t.Error("metadata should be removed")
	}
	if _, ok := fx.objects.data[file.ObjectKey]; ok {
		t.Error("object content should be removed")
	}
	used, _ := fx.files.UsedBytes(ctx, "user-1")
	if used != 0 {
		t.Errorf("used bytes = %d, want 0", used)
	}
	// The name is free again.
	if _, err := fx.upload("user-1", "", "beleska.txt", []byte("opet")); err != nil {
		t.Errorf("name should be reusable after delete: %v", err)
	}
}

func TestDeleteOfForeignOrMissingFileIsNotFound(t *testing.T) {
	fx := newFileFixture()
	ctx := context.Background()

	file, err := fx.upload("user-1", "", "tajna.txt", []byte("tajna"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := fx.svc.Delete(ctx, "user-2", file.ID); err != model.ErrFileNotFound {
		t.Errorf("foreign file: got %v, want ErrFileNotFound", err)
	}
	if _, ok := fx.files.files[file.ID]; !ok {
		t.Error("another user's delete must not remove the file")
	}
	if err := fx.svc.Delete(ctx, "user-1", "nepostojeci-id"); err != model.ErrFileNotFound {
		t.Errorf("missing file: got %v, want ErrFileNotFound", err)
	}
}

func TestUsageCountsOnlyOwnFiles(t *testing.T) {
	fx := newFileFixture()
	fx.quota.limit = 100

	empty, err := fx.svc.Usage(context.Background(), "user-1")
	if err != nil || empty.QuotaBytes != 100 || empty.UsedBytes != 0 {
		t.Fatalf("user without files: got %+v, %v", empty, err)
	}

	for _, u := range []struct{ owner, name, data string }{
		{"user-1", "a.txt", "hello"},
		{"user-1", "b.txt", "world!"},
		{"user-2", "a.txt", "somebody else"},
	} {
		if _, err := fx.upload(u.owner, "", u.name, []byte(u.data)); err != nil {
			t.Fatalf("upload %s: %v", u.name, err)
		}
	}

	usage, err := fx.svc.Usage(context.Background(), "user-1")
	if err != nil || usage.QuotaBytes != 100 || usage.UsedBytes != 11 {
		t.Fatalf("got %+v, %v; want quota 100 and used 11", usage, err)
	}
}

func TestUsagePropagatesQuotaProviderError(t *testing.T) {
	fx := newFileFixture()
	fx.quota.err = model.ErrQuotaUnavailable

	if _, err := fx.svc.Usage(context.Background(), "user-1"); !errors.Is(err, model.ErrQuotaUnavailable) {
		t.Fatalf("got %v, want ErrQuotaUnavailable", err)
	}
}
