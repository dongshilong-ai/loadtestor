package api

import (
	"net/http"

	"example.com/loadtest/web"
)

// NewRouter wires the REST API routes onto a Go 1.22 ServeMux.
func NewRouter(s Store) http.Handler {
	h := &handlers{store: s}
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/v1/templates", h.createTemplate)
	mux.HandleFunc("GET /api/v1/templates", h.listTemplates)
	mux.HandleFunc("GET /api/v1/templates/{id}", h.getTemplate)
	mux.HandleFunc("PUT /api/v1/templates/{id}", h.updateTemplate)
	mux.HandleFunc("DELETE /api/v1/templates/{id}", h.deleteTemplate)
	mux.HandleFunc("POST /api/v1/templates/{id}/validate", h.validateTemplate)

	mux.HandleFunc("POST /api/v1/rules", h.createRule)
	mux.HandleFunc("GET /api/v1/templates/{id}/rules", h.listRules)
	mux.HandleFunc("PUT /api/v1/rules/{id}", h.updateRule)
	mux.HandleFunc("DELETE /api/v1/rules/{id}", h.deleteRule)

	mux.HandleFunc("POST /api/v1/mixes", h.createMix)
	mux.HandleFunc("GET /api/v1/mixes", h.listMixes)
	mux.HandleFunc("GET /api/v1/mixes/{id}", h.getMix)
	mux.HandleFunc("PUT /api/v1/mixes/{id}", h.updateMix)
	mux.HandleFunc("DELETE /api/v1/mixes/{id}", h.deleteMix)

	mux.HandleFunc("GET /api/v1/instruments", h.listInstruments)

	// Static editor UI. More specific /api/v1 patterns above take precedence.
	mux.Handle("GET /", http.FileServerFS(web.FS))

	return mux
}
