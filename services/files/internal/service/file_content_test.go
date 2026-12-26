package service

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/repository"
)

func (s *fakeFileStore) UpdateContent(ctx context.Context, f *model.File, previousKey string) error {
	stored, ok := s.files[f.ID]
	if !ok || stored.ObjectKey != previousKey {
		return repository.ErrNotFound
	}
	updated := *f
	s.files[f.ID] = &updated
	return nil
}

func (f *fileFixture) replace(owner, fileID string, data []byte) (*model.File, error) {
	return f.svc.ReplaceContent(context.Background(), owner, fileID, bytes.NewReader(data))
}

func mustUpload(t *testing.T, fx *fileFixture, name string, data []byte) model.File {
	t.Helper()
	file, err := fx.upload("user-1", "", name, data)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	return *file
}

// assertUnchanged checks that the first version is still there and nothing else is stored.
func assertUnchanged(t *testing.T, fx *fileFixture, before model.File, content []byte) {
	t.Helper()
	if *fx.files.files[before.ID] != before {
		t.Errorf("metadata changed: %+v", fx.files.files[before.ID])
	}
	if len(fx.objects.data) != 1 || !bytes.Equal(fx.objects.data[before.ObjectKey], content) {
		t.Errorf("stored content changed, objects: %d", len(fx.objects.data))
	}
}

func TestReplaceContent(t *testing.T) {
	fx := newFileFixture()
	before := mustUpload(t, fx, "beleska.txt", []byte("staro"))

	after, err := fx.replace("user-1", before.ID, []byte("novi sadrzaj"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if after.ID != before.ID || after.Name != before.Name || after.ParentID != before.ParentID || !after.CreatedAt.Equal(before.CreatedAt) {
		t.Errorf("identity of the file changed: %+v", after)
	}
	if after.Size != 12 || after.SHA256 == before.SHA256 || after.UpdatedAt.Before(before.UpdatedAt) {
		t.Errorf("metadata not updated: %+v", after)
	}
	if len(fx.objects.data) != 1 || string(fx.objects.data[after.ObjectKey]) != "novi sadrzaj" {
		t.Errorf("only the new content must be stored, objects: %d", len(fx.objects.data))
	}
}

func TestReplaceContentRejectsInvalidRequests(t *testing.T) {
	old := []byte("staro")
	tests := []struct {
		name  string
		owner string
		data  []byte
		want  error
	}{
		{"another user", "user-2", []byte("novo"), model.ErrFileNotFound},
		{"type does not match the extension", "user-1", pngData, model.ErrUnsupportedFileType},
		{"too large", "user-1", bytes.Repeat([]byte("a"), int(model.MaxFileSize)+1), model.ErrFileTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFileFixture()
			before := mustUpload(t, fx, "beleska.txt", old)

			if _, err := fx.replace(tt.owner, before.ID, tt.data); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			assertUnchanged(t, fx, before, old)
		})
	}

	if _, err := newFileFixture().replace("user-1", "nepostojeci-id", old); !errors.Is(err, model.ErrFileNotFound) {
		t.Errorf("missing file: got %v, want ErrFileNotFound", err)
	}
}

func TestReplaceContentChecksOnlyTheDifferenceInSize(t *testing.T) {
	fx := newFileFixture()
	fx.quota.limit = 10
	old := []byte("12345678")
	before := mustUpload(t, fx, "a.txt", old)

	if _, err := fx.replace("user-1", before.ID, []byte("12345678901")); !errors.Is(err, model.ErrQuotaExceeded) {
		t.Fatalf("got %v, want ErrQuotaExceeded", err)
	}
	assertUnchanged(t, fx, before, old)

	if _, err := fx.replace("user-1", before.ID, []byte("1234567890")); err != nil {
		t.Fatalf("a version that exactly fills the quota must be accepted: %v", err)
	}

	fx.quota.limit = 1
	if _, err := fx.replace("user-1", before.ID, []byte("12345")); err != nil {
		t.Fatalf("a smaller version must always be accepted: %v", err)
	}
}

func TestReplaceContentKeepsOldVersionWhenStoreFails(t *testing.T) {
	fx := newFileFixture()
	old := []byte("staro")
	before := mustUpload(t, fx, "beleska.txt", old)
	fx.objects.putErr = errors.New("object store down")

	if _, err := fx.replace("user-1", before.ID, []byte("novo")); err == nil {
		t.Fatal("expected an error")
	}
	assertUnchanged(t, fx, before, old)
}

type failingUpdateStore struct {
	*fakeFileStore
	err error
}

func (s failingUpdateStore) UpdateContent(ctx context.Context, f *model.File, previousKey string) error {
	return s.err
}

func TestReplaceContentWhenFileChangedInTheMeantime(t *testing.T) {
	fx := newFileFixture()
	old := []byte("staro")
	before := mustUpload(t, fx, "beleska.txt", old)
	fx.svc.files = failingUpdateStore{fx.files, repository.ErrNotFound}

	if _, err := fx.replace("user-1", before.ID, []byte("novo")); !errors.Is(err, model.ErrFileChanged) {
		t.Fatalf("got %v, want ErrFileChanged", err)
	}
	assertUnchanged(t, fx, before, old)
}

func TestReplaceContentNeverDeletesContentWhenUpdateIsUncertain(t *testing.T) {
	fx := newFileFixture()
	before := mustUpload(t, fx, "beleska.txt", []byte("staro"))
	fx.svc.files = failingUpdateStore{fx.files, errors.New("connection lost")}

	if _, err := fx.replace("user-1", before.ID, []byte("novo")); err == nil {
		t.Fatal("expected an error")
	}
	if len(fx.objects.data) != 2 {
		t.Errorf("both versions must be kept, objects: %d", len(fx.objects.data))
	}
}
