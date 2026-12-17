package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/loadtest/internal/store"
)

type createEventRequest struct {
	ShardID int    `json:"shard_id"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

func validEventLevel(level string) bool {
	switch level {
	case "info", "warn", "error":
		return true
	default:
		return false
	}
}

func (h *handlers) createEvent(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if _, err := h.store.GetRun(ctx, id); err != nil {
		h.storeError(w, err)
		return
	}
	var req createEventRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if !validEventLevel(req.Level) {
		writeError(w, http.StatusBadRequest, "level must be info, warn or error")
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		writeError(w, http.StatusBadRequest, "message is required")
		return
	}
	rec := store.EventRecord{
		RunID:   id,
		ShardID: req.ShardID,
		TS:      time.Now().UTC(),
		Level:   req.Level,
		Message: req.Message,
	}
	if err := h.store.AddEvent(ctx, rec); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (h *handlers) listEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if _, err := h.store.GetRun(ctx, id); err != nil {
		h.storeError(w, err)
		return
	}
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "limit must be a non-negative integer")
			return
		}
		limit = n
	}
	events, err := h.store.ListEvents(ctx, id, limit)
	if err != nil {
		h.storeError(w, err)
		return
	}
	if events == nil {
		events = []store.EventRecord{}
	}
	writeJSON(w, http.StatusOK, events)
}
