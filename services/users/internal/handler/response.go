package handler

import (
	"log"
	"net/http"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/pkg/httpx"
)

const maxRequestBodyLen = 1 << 14

type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

type validationErrorBody struct {
	Error   string            `json:"error"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields"`
}

func internalError(w http.ResponseWriter, msg string, err error) {
	log.Printf("%s: %v", msg, err)
	httpx.WriteJSON(w, http.StatusInternalServerError, errorBody{
		Error:   "INTERNAL_ERROR",
		Message: "Something went wrong, please try again later",
	})
}
