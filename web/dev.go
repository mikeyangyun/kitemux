//go:build !webui

// Package web leaves the UI to Vite during development.
package web

import "net/http"

func Handler() http.Handler {
	return http.NotFoundHandler()
}
