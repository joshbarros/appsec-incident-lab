package httpapi

import (
	"net/http"
	"os"
)

// openAPISpecHandler serves the OpenAPI 3.1 YAML spec.
// The spec is read from docs/openapi.yml at runtime.
func (a *API) openAPISpecHandler(w http.ResponseWriter, r *http.Request) {
	// Try repo root first (local dev), then current working directory (container).
	paths := []string{
		"./docs/openapi.yml",
		"../docs/openapi.yml",
		"/app/docs/openapi.yml",
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err == nil {
			w.Header().Set("Content-Type", "application/yaml")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
			return
		}
	}
	http.Error(w, "openapi.yml not found", http.StatusNotFound)
}
