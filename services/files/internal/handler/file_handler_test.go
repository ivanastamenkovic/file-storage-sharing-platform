package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/repository"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/service"
)

type fakeFiles struct {
	file model.File
}

func (f *fakeFiles) Create(ctx context.Context, file *model.File) error {
	f.file = *file
	return nil
}

func (f *fakeFiles) UsedBytes(ctx context.Context, ownerID string) (int64, error) {
	return f.file.Size, nil
}

func (f *fakeFiles) UsedBytesByOwner(ctx context.Context) ([]model.OwnerUsage, error) {
	return []model.OwnerUsage{{UserID: f.file.OwnerID, UsedBytes: f.file.Size}}, nil
}

func (f *fakeFiles) FindByID(ctx context.Context, id string) (*model.File, error) {
	if id != f.file.ID {
		return nil, repository.ErrNotFound
	}
	file := f.file
	return &file, nil
}

func (f *fakeFiles) UpdateName(ctx context.Context, id, name string, updatedAt time.Time) error {
	f.file.Name = name
	return nil
}

func (f *fakeFiles) UpdateContent(ctx context.Context, file *model.File, previousKey string) error {
	f.file = *file
	return nil
}

func (f *fakeFiles) Delete(ctx context.Context, id string) error {
	return nil
}

type fakeObjects map[string][]byte

func (o fakeObjects) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	data, err := io.ReadAll(r)
	o[key] = data
	return err
}

func (o fakeObjects) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(o[key])), nil
}

func (o fakeObjects) Delete(ctx context.Context, key string) error {
	delete(o, key)
	return nil
}

type fakeQuota struct{}

func (fakeQuota) QuotaBytes(ctx context.Context, userID string) (int64, error) {
	return 1 << 30, nil
}

func sendFile(t *testing.T, mux *http.ServeMux, method, path, user, field string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile(field, "beleska.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(method, path, &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	if user != "" {
		req.Header.Set("X-User-Id", user)
	}
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	return res
}

func TestUploadAndReplaceContent(t *testing.T) {
	objects := fakeObjects{}
	mux := http.NewServeMux()
	NewFileHandler(service.NewFileService(&fakeFiles{}, nil, objects, fakeQuota{})).Register(mux)

	res := sendFile(t, mux, http.MethodPost, "/files", "user-1", "file", []byte("staro"))
	if res.Code != http.StatusCreated {
		t.Fatalf("upload: got %d %s", res.Code, res.Body)
	}
	var uploaded model.File
	if err := json.Unmarshal(res.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	path := "/files/" + uploaded.ID + "/content"
	tooLarge := bytes.Repeat([]byte("a"), int(model.MaxFileSize)+(2<<20))

	tests := []struct {
		name  string
		path  string
		user  string
		field string
		data  []byte
		want  int
	}{
		{"no identity", path, "", "file", []byte("novo"), http.StatusUnauthorized},
		{"another user", path, "user-2", "file", []byte("novo"), http.StatusNotFound},
		{"missing file", "/files/nepostojeci-id/content", "user-1", "file", []byte("novo"), http.StatusNotFound},
		{"missing file part", path, "user-1", "other", []byte("novo"), http.StatusBadRequest},
		{"too large", path, "user-1", "file", tooLarge, http.StatusRequestEntityTooLarge},
		{"new version", path, "user-1", "file", []byte("novi sadrzaj"), http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if res := sendFile(t, mux, http.MethodPut, tt.path, tt.user, tt.field, tt.data); res.Code != tt.want {
				t.Fatalf("got %d %s, want %d", res.Code, res.Body, tt.want)
			}
		})
	}

	if len(objects) != 1 {
		t.Fatalf("expected one stored object, got %d", len(objects))
	}
	for _, data := range objects {
		if string(data) != "novi sadrzaj" {
			t.Errorf("unexpected content %q", data)
		}
	}
}

func TestUsageByOwner(t *testing.T) {
	files := &fakeFiles{file: model.File{ID: "1", OwnerID: "user-1", Size: 42}}
	mux := http.NewServeMux()
	NewFileHandler(service.NewFileService(files, nil, fakeObjects{}, fakeQuota{})).Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/internal/usage", nil))

	want := `{"usage":[{"userId":"user-1","usedBytes":42}]}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Fatalf("got %d %s, want 200 %s", rec.Code, got, want)
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &out
}

func TestRejectedFilesAreLogged(t *testing.T) {
	html := []byte("<html><script>alert(1)</script></html>")
	tests := []struct {
		name       string
		method     string
		path       string
		data       []byte
		wantStatus int
		wantLog    string
	}{
		{"wrong type", http.MethodPost, "/files", html, http.StatusUnsupportedMediaType, `reason=UNSUPPORTED_FILE_TYPE file_name="beleska.txt"`},
		{"wrong type of new version", http.MethodPut, "/files/1/content", html, http.StatusUnsupportedMediaType, `reason=UNSUPPORTED_FILE_TYPE file_name="beleska.txt"`},
		{"one byte too large", http.MethodPost, "/files", bytes.Repeat([]byte("a"), int(model.MaxFileSize)+1), http.StatusRequestEntityTooLarge, `reason=FILE_TOO_LARGE file_name="beleska.txt"`},
		{"request too large", http.MethodPost, "/files", bytes.Repeat([]byte("a"), int(model.MaxFileSize)+(2<<20)), http.StatusRequestEntityTooLarge, `reason=FILE_TOO_LARGE file_name=""`},
		{"allowed file", http.MethodPost, "/files", []byte("zdravo"), http.StatusCreated, ""},
		{"missing file", http.MethodPut, "/files/2/content", []byte("zdravo"), http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := &fakeFiles{file: model.File{ID: "1", OwnerID: "user-1", Name: "beleska.txt"}}
			mux := http.NewServeMux()
			NewFileHandler(service.NewFileService(files, nil, fakeObjects{}, fakeQuota{})).Register(mux)
			out := captureLog(t)

			res := sendFile(t, mux, tt.method, tt.path, "user-1", "file", tt.data)

			if res.Code != tt.wantStatus {
				t.Fatalf("got %d, want %d", res.Code, tt.wantStatus)
			}
			got := out.String()
			if tt.wantLog == "" {
				if strings.Contains(got, "event=file_rejected") {
					t.Errorf("unexpected entry: %q", got)
				}
				return
			}
			if strings.Count(got, "event=file_rejected") != 1 || !strings.Contains(got, `user_id="user-1" `+tt.wantLog) {
				t.Errorf("got %q, want one entry with %q", got, tt.wantLog)
			}
		})
	}
}

func TestRejectedFileNameCannotForgeLogEntry(t *testing.T) {
	out := captureLog(t)

	logRejectedFile("user-1", "a.txt\nevent=file_rejected user_id=\"user-2\"", model.ErrUnsupportedFileType)

	if got := strings.Count(out.String(), "\n"); got != 1 {
		t.Errorf("expected one line, got %d: %q", got, out.String())
	}
}
