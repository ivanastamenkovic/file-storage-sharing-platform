package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/model"
	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/files/internal/service"
)

type FileHandler struct {
	svc *service.FileService
}

func NewFileHandler(svc *service.FileService) *FileHandler {
	return &FileHandler{svc: svc}
}

func (h *FileHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /files", h.Upload)
	mux.HandleFunc("GET /files/{id}/download", h.Download)
	mux.HandleFunc("PUT /files/{id}/content", h.ReplaceContent)
	mux.HandleFunc("PATCH /files/{id}", h.Rename)
	mux.HandleFunc("DELETE /files/{id}", h.Delete)
	mux.HandleFunc("GET /usage", h.Usage)
	mux.HandleFunc("GET /internal/usage", h.UsageByOwner)
}

func (h *FileHandler) Upload(w http.ResponseWriter, r *http.Request) {
	ownerID := userID(r)
	if ownerID == "" {
		writeError(w, model.ErrUnauthorized)
		return
	}

	part, header, err := parseUpload(w, r)
	if err != nil {
		logRejectedFile(ownerID, "", err)
		writeError(w, err)
		return
	}
	defer closeUpload(r, part)

	file, err := h.svc.Upload(r.Context(), ownerID, r.FormValue("parentId"), header.Filename, part)
	if err != nil {
		logRejectedFile(ownerID, header.Filename, err)
		writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, file)
}

func (h *FileHandler) Rename(w http.ResponseWriter, r *http.Request) {
	ownerID := userID(r)
	if ownerID == "" {
		writeError(w, model.ErrUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, model.ErrInvalidRequest)
		return
	}
	file, err := h.svc.Rename(r.Context(), ownerID, r.PathValue("id"), req.Name)
	if err != nil {
		logRejectedFile(ownerID, req.Name, err)
		writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, file)
}

func (h *FileHandler) Download(w http.ResponseWriter, r *http.Request) {
	ownerID := userID(r)
	if ownerID == "" {
		writeError(w, model.ErrUnauthorized)
		return
	}

	file, content, err := h.svc.Download(r.Context(), ownerID, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	defer func() { _ = content.Close() }()

	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if _, err := io.Copy(w, content); err != nil {
		log.Printf("download of file %s interrupted: %v", file.ID, err)
		return
	}
	log.Printf("file %s downloaded by user %s", file.ID, ownerID)
}

func (h *FileHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ownerID := userID(r)
	if ownerID == "" {
		writeError(w, model.ErrUnauthorized)
		return
	}

	if err := h.svc.Delete(r.Context(), ownerID, r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *FileHandler) Usage(w http.ResponseWriter, r *http.Request) {
	ownerID := userID(r)
	if ownerID == "" {
		writeError(w, model.ErrUnauthorized)
		return
	}

	usage, err := h.svc.Usage(r.Context(), ownerID)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, usage)
}

func (h *FileHandler) UsageByOwner(w http.ResponseWriter, r *http.Request) {
	usage, err := h.svc.UsageByOwner(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]model.OwnerUsage{"usage": usage})
}

func (h *FileHandler) ReplaceContent(w http.ResponseWriter, r *http.Request) {
	ownerID := userID(r)
	if ownerID == "" {
		writeError(w, model.ErrUnauthorized)
		return
	}

	part, header, err := parseUpload(w, r)
	if err != nil {
		logRejectedFile(ownerID, "", err)
		writeError(w, err)
		return
	}
	defer closeUpload(r, part)

	file, err := h.svc.ReplaceContent(r.Context(), ownerID, r.PathValue("id"), part)
	if err != nil {
		logRejectedFile(ownerID, header.Filename, err)
		writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, file)
}

func parseUpload(w http.ResponseWriter, r *http.Request) (multipart.File, *multipart.FileHeader, error) {
	r.Body = http.MaxBytesReader(w, r.Body, model.MaxFileSize+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, nil, model.ErrFileTooLarge
		}
		return nil, nil, model.ErrInvalidRequest
	}
	part, header, err := r.FormFile("file")
	if err != nil {
		return nil, nil, model.ErrInvalidRequest
	}
	return part, header, nil
}

func closeUpload(r *http.Request, part multipart.File) {
	_ = part.Close()
	_ = r.MultipartForm.RemoveAll()
}

func logRejectedFile(userID, name string, err error) {
	var reason string
	switch {
	case errors.Is(err, model.ErrFileTooLarge):
		reason = model.ErrFileTooLarge.Code
	case errors.Is(err, model.ErrUnsupportedFileType):
		reason = model.ErrUnsupportedFileType.Code
	default:
		return
	}
	log.Printf("event=file_rejected at=%s user_id=%q reason=%s file_name=%q",
		time.Now().UTC().Format(time.RFC3339), userID, reason, name)
}
