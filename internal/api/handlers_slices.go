package api

import (
	"net/http"
	"strconv"
	"strings"

	"example.com/loadtest/internal/store"
)

type claimSliceRequest struct {
	WorkerID string `json:"worker_id"`
}

type completeSliceRequest struct {
	Status string `json:"status"`
}

type releaseSliceRequest struct {
	WorkerID string `json:"worker_id"`
}

type sliceStatusResponse struct {
	RunID string `json:"run_id"`
	store.SliceStatus
}

func (h *handlers) claimSlice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if _, err := h.store.GetRun(ctx, id); err != nil {
		h.storeError(w, err)
		return
	}
	var req claimSliceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	workerID := strings.TrimSpace(req.WorkerID)
	if workerID == "" {
		writeError(w, http.StatusBadRequest, "worker_id is required")
		return
	}
	slice, found, err := h.store.ClaimSlice(ctx, id, workerID)
	if err != nil {
		h.storeError(w, err)
		return
	}
	if !found {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, slice)
}

func (h *handlers) completeSlice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	sliceID, err := strconv.ParseInt(r.PathValue("slice_id"), 10, 64)
	if err != nil || sliceID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid slice_id")
		return
	}
	ctx := r.Context()
	if _, err := h.store.GetRun(ctx, id); err != nil {
		h.storeError(w, err)
		return
	}
	var req completeSliceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if status != "DONE" && status != "FAILED" {
		writeError(w, http.StatusBadRequest, "status must be DONE or FAILED")
		return
	}
	if err := h.store.CompleteSlice(ctx, id, sliceID, status); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": status})
}

func (h *handlers) releaseSlice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	sliceID, err := strconv.ParseInt(r.PathValue("slice_id"), 10, 64)
	if err != nil || sliceID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid slice_id")
		return
	}
	ctx := r.Context()
	if _, err := h.store.GetRun(ctx, id); err != nil {
		h.storeError(w, err)
		return
	}
	var req releaseSliceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	workerID := strings.TrimSpace(req.WorkerID)
	if workerID == "" {
		writeError(w, http.StatusBadRequest, "worker_id is required")
		return
	}
	if err := h.store.ReleaseSlice(ctx, id, sliceID, workerID); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "PENDING"})
}

func (h *handlers) sliceStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if _, err := h.store.GetRun(ctx, id); err != nil {
		h.storeError(w, err)
		return
	}
	status, err := h.store.SliceStatus(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sliceStatusResponse{RunID: id, SliceStatus: status})
}
