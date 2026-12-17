package api

import (
	"errors"
	"net/http"

	"example.com/loadtest/internal/model"
	"example.com/loadtest/internal/store"
)

type planRequest struct {
	Name          string          `json:"name"`
	RatePerWorker float64         `json:"rate_per_worker"`
	Items         []model.MixItem `json:"items"`
}

const defaultRatePerWorker = 500

func validatePlan(req planRequest) string {
	if req.Name == "" {
		return "name is required"
	}
	if len(req.Items) == 0 {
		return "items are required"
	}
	if req.RatePerWorker < 0 {
		return "rate_per_worker must be non-negative"
	}
	for _, it := range req.Items {
		if it.Weight < 0 {
			return "weights must be non-negative"
		}
	}
	return ""
}

// planTemplatesExist verifies every referenced template exists, writing a 404
// when one does not. The second return value reports whether the handler may
// continue.
func (h *handlers) planTemplatesExist(w http.ResponseWriter, r *http.Request, items []model.MixItem) bool {
	for _, it := range items {
		if !isValidUUID(it.TemplateID) {
			writeError(w, http.StatusNotFound, "template not found")
			return false
		}
		if _, err := h.store.GetTemplate(r.Context(), it.TemplateID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "template not found")
				return false
			}
			h.storeError(w, err)
			return false
		}
	}
	return true
}

func (h *handlers) createPlan(w http.ResponseWriter, r *http.Request) {
	var req planRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if msg := validatePlan(req); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if !h.planTemplatesExist(w, r, req.Items) {
		return
	}
	if req.RatePerWorker == 0 {
		req.RatePerWorker = defaultRatePerWorker
	}
	id, err := newUUID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	plan := store.MixRecord{
		ID:            id,
		Name:          req.Name,
		Items:         req.Items,
		RatePerWorker: req.RatePerWorker,
	}
	if err := h.store.CreateMix(r.Context(), plan); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, plan)
}

func (h *handlers) listPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.store.ListMixes(r.Context())
	if err != nil {
		h.storeError(w, err)
		return
	}
	if plans == nil {
		plans = []store.MixRecord{}
	}
	writeJSON(w, http.StatusOK, plans)
}

func (h *handlers) getPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	plan, err := h.store.GetMix(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (h *handlers) updatePlan(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var req planRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if msg := validatePlan(req); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if !h.planTemplatesExist(w, r, req.Items) {
		return
	}
	if req.RatePerWorker == 0 {
		req.RatePerWorker = defaultRatePerWorker
	}
	plan := store.MixRecord{
		ID:            id,
		Name:          req.Name,
		Items:         req.Items,
		RatePerWorker: req.RatePerWorker,
	}
	if err := h.store.UpdateMix(r.Context(), plan); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (h *handlers) deletePlan(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteMix(r.Context(), id); err != nil {
		h.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listPlanRuns(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if _, err := h.store.GetMix(ctx, id); err != nil {
		h.storeError(w, err)
		return
	}
	runs, err := h.store.ListRuns(ctx)
	if err != nil {
		h.storeError(w, err)
		return
	}
	views, err := h.runViews(ctx, runs)
	if err != nil {
		h.storeError(w, err)
		return
	}
	out := make([]runView, 0)
	for _, v := range views {
		if v.MixID == id {
			out = append(out, v)
		}
	}
	writeJSON(w, http.StatusOK, out)
}
