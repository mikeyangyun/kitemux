//go:build webui

// Package web serves the built console from the KiteMux executable.
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

const Development = false

//go:embed dist
var bundle embed.FS

func Handler() http.Handler {
	assets, err := fs.Sub(bundle, "dist")
	if err != nil {
		panic(err)
	}
	files := http.FileServerFS(assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/manifest.webmanifest" {
			w.Header().Set("Content-Type", "application/manifest+json")
		}
		files.ServeHTTP(w, r)
	})
}
