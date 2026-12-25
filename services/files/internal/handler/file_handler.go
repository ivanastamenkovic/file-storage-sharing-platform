package handler

import (
	"errors"
	"net/http"
	"encoding/json"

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
	mux.HandleFunc("DELETE /files/{id}", h.Delete)
	mux.HandleFunc("PATCH /files/{id}", h.Rename)
}

// Upload expects multipart/form-data with a "file" part and an optional "parentId" field.
func (h *FileHandler) Upload(w http.ResponseWriter, r *http.Request) {
	ownerID := userID(r)
	if ownerID == "" {
		writeError(w, model.ErrUnauthorized)
		return
	}

	// The file itself is limited in the service; this limit adds room for the multipart envelope.
	r.Body = http.MaxBytesReader(w, r.Body, model.MaxFileSize+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, model.ErrFileTooLarge)
			return
		}
		writeError(w, model.ErrInvalidRequest)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	part, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, model.ErrInvalidRequest)
		return
	}
	defer func() { _ = part.Close() }()

	file, err := h.svc.Upload(r.Context(), ownerID, r.FormValue("parentId"), header.Filename, part)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, file)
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
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, file)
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
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
