package api

import (
	"embed"
	"net/http"
)

//go:embed openapi.yaml
var specification embed.FS

func Handler() http.Handler {
	files := http.FileServerFS(specification)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}
