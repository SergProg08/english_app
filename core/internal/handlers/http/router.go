package httpapi

import "net/http"

func NewMux(health http.Handler, authHandler *AuthHandler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/health", health)
	mux.Handle("GET /api/v1/ready", health)
	authHandler.Register(mux)

	return mux
}
