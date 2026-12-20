package httpapi

import (
	"encoding/json"
	"net/http"
)

func (handler *AuthHandler) writeError(w http.ResponseWriter, status int, code string) {
	handler.writeNoStore(w)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorResponse{Error: errorBody{Code: code}})
}

func (handler *AuthHandler) writeNoStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}
