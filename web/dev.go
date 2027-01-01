//go:build !webui

// Package web leaves the UI to Vite during development.
package web

import "net/http"

const Development = true

func Handler() http.Handler {
	return http.NotFoundHandler()
}
