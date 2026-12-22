package api

import (
	"net/http"
	"strings"

	"example.com/loadtest/web"
)

// NewRouter wires the REST API routes onto a Go 1.22 ServeMux. Runs are
// planned and persisted, but no workload orchestrator is attached.
func NewRouter(s Store) http.Handler {
	return NewRouterWithRuns(s, nil)
}

// NewRouterWithRuns wires the REST API routes with an optional RunService for
// starting and stopping run workloads. When runs is nil, runs stay PENDING.
func NewRouterWithRuns(s Store, runs RunService) http.Handler {
	h := &handlers{store: s, runs: runs}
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

	mux.HandleFunc("POST /api/v1/plans", h.createPlan)
	mux.HandleFunc("GET /api/v1/plans", h.listPlans)
	mux.HandleFunc("GET /api/v1/plans/{id}", h.getPlan)
	mux.HandleFunc("PUT /api/v1/plans/{id}", h.updatePlan)
	mux.HandleFunc("DELETE /api/v1/plans/{id}", h.deletePlan)
	mux.HandleFunc("GET /api/v1/plans/{id}/runs", h.listPlanRuns)
	mux.HandleFunc("POST /api/v1/plans/{id}/preview", h.previewPlan)

	mux.HandleFunc("GET /api/v1/instruments", h.listInstruments)

	mux.HandleFunc("GET /api/v1/worker-users", h.listWorkerUsers)
	mux.HandleFunc("POST /api/v1/worker-users", h.createWorkerUser)
	mux.HandleFunc("POST /api/v1/worker-users/import", h.importWorkerUsers)
	mux.HandleFunc("POST /api/v1/worker-users/claim", h.claimWorkerUser)
	mux.HandleFunc("GET /api/v1/worker-users/{id}", h.getWorkerUser)
	mux.HandleFunc("PUT /api/v1/worker-users/{id}", h.updateWorkerUser)
	mux.HandleFunc("DELETE /api/v1/worker-users/{id}", h.deleteWorkerUser)
	mux.HandleFunc("POST /api/v1/worker-users/{id}/release", h.releaseWorkerUser)
	mux.HandleFunc("POST /api/v1/worker-users/test-all", h.testAllWorkerUsers)
	mux.HandleFunc("POST /api/v1/worker-users/{id}/test", h.testWorkerUser)

	mux.HandleFunc("POST /api/v1/runs/plan", h.planRun)
	mux.HandleFunc("POST /api/v1/runs", h.createRun)
	mux.HandleFunc("GET /api/v1/runs", h.listRuns)
	mux.HandleFunc("GET /api/v1/runs/{id}", h.getRun)
	mux.HandleFunc("GET /api/v1/runs/{id}/status", h.getRunStatus)
	mux.HandleFunc("POST /api/v1/runs/{id}/slices/claim", h.claimSlice)
	mux.HandleFunc("POST /api/v1/runs/{id}/slices/{slice_id}/complete", h.completeSlice)
	mux.HandleFunc("POST /api/v1/runs/{id}/slices/{slice_id}/release", h.releaseSlice)
	mux.HandleFunc("GET /api/v1/runs/{id}/slices/status", h.sliceStatus)
	mux.HandleFunc("POST /api/v1/runs/{id}/stop", h.stopRun)
	mux.HandleFunc("POST /api/v1/runs/{id}/stats", h.createRunStats)
	mux.HandleFunc("POST /api/v1/runs/{id}/events", h.createEvent)
	mux.HandleFunc("GET /api/v1/runs/{id}/events", h.listEvents)

	// Liveness/readiness endpoint for Kubernetes probes.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})

	// Static control UI. More specific /api/v1 patterns above take precedence.
	// Hashed bundles are immutable; index.html must be revalidated so a rebuilt
	// UI is picked up immediately.
	static := http.FileServerFS(web.FS())
	mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		static.ServeHTTP(w, r)
	}))

	return mux
}
