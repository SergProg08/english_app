package app

import "errors"

var (
	errHTTPDrainTimeout = errors.New("HTTP handlers did not stop within drain timeout")
	errHTTPStopped      = errors.New("HTTP server stopped unexpectedly")
)
