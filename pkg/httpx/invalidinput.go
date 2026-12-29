package httpx

import (
	"bytes"
	"encoding/json"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

type badRequestRecorder struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (r *badRequestRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *badRequestRecorder) Write(data []byte) (int, error) {
	if r.status == http.StatusBadRequest {
		r.body.Write(data)
	}
	return r.ResponseWriter.Write(data)
}

func (r *badRequestRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func LogInvalidInput(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := &badRequestRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		if recorder.status != http.StatusBadRequest {
			return
		}

		var body struct {
			Error  string            `json:"error"`
			Fields map[string]string `json:"fields"`
		}
		_ = json.Unmarshal(recorder.body.Bytes(), &body)
		fields := slices.Sorted(maps.Keys(body.Fields))
		log.Printf("event=invalid_input at=%s method=%s path=%q user_id=%q code=%q fields=%q",
			time.Now().UTC().Format(time.RFC3339), r.Method, r.URL.Path,
			r.Header.Get("X-User-Id"), body.Error, strings.Join(fields, ","))
	})
}
