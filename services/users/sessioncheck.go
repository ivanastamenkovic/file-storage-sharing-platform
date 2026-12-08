package main

import (
	"net/http"
)

const maxJTILen = 128

type sessionCheckService struct {
	revoked *revokedTokenStore
}

func (s *sessionCheckService) check(w http.ResponseWriter, r *http.Request) {
	jti := r.PathValue("jti")
	if jti == "" || len(jti) > maxJTILen {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "INVALID_JTI", Message: "Token id is not valid"})
		return
	}

	revoked, err := s.revoked.IsRevoked(r.Context(), jti)
	if err != nil {
		internalError(w, "check revoked session", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"revoked": revoked})
}