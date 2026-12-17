package api

import (
	"net/http"

	"example.com/loadtest/internal/model"
	"example.com/loadtest/internal/store"
	"example.com/loadtest/internal/worker"
)

type planRunRequest struct {
	TargetRate  float64 `json:"target_rate"`
	DurationSec int     `json:"duration_sec"`
	WorkerCount int     `json:"worker_count"`
	Seed        int64   `json:"seed"`
}

type planShard struct {
	ID         int     `json:"id"`
	StartIndex int64   `json:"start_index"`
	Count      int64   `json:"count"`
	Rate       float64 `json:"rate"`
	Seed       int64   `json:"seed"`
}

type planRunResponse struct {
	Total       int64       `json:"total"`
	WorkerCount int         `json:"worker_count"`
	Shards      []planShard `json:"shards"`
}

type createRunRequest struct {
	Name        string   `json:"name"`
	MixID       string   `json:"mix_id"`
	TargetRate  float64  `json:"target_rate"`
	DurationSec int      `json:"duration_sec"`
	WorkerCount int      `json:"worker_count"`
	Endpoints   []string `json:"endpoints"`
	Seed        int64    `json:"seed"`
}

type statusShard struct {
	ID         int     `json:"id"`
	StartIndex int64   `json:"start_index"`
	Count      int64   `json:"count"`
	Rate       float64 `json:"rate"`
	State      string  `json:"state"`
}

type runStatusResponse struct {
	ID            string        `json:"id"`
	State         string        `json:"state"`
	TotalMessages int64         `json:"total_messages"`
	Shards        []statusShard `json:"shards"`
}

func validateCreateRun(req createRunRequest) string {
	if req.Name == "" {
		return "name is required"
	}
	if req.TargetRate <= 0 {
		return "target_rate must be positive"
	}
	if req.DurationSec <= 0 {
		return "duration_sec must be positive"
	}
	if req.WorkerCount <= 0 {
		return "worker_count must be positive"
	}
	if len(req.Endpoints) == 0 {
		return "endpoints are required"
	}
	if req.MixID != "" && !isValidUUID(req.MixID) {
		return "mix_id must be a valid UUID"
	}
	return ""
}

func recordToModel(r store.RunRecord) model.Run {
	return model.Run{
		ID:          r.ID,
		Name:        r.Name,
		MixID:       r.MixID,
		TargetRate:  r.TargetRate,
		DurationSec: r.DurationSec,
		WorkerCount: r.WorkerCount,
		Endpoints:   r.Endpoints,
		Seed:        r.Seed,
		State:       model.RunState(r.State),
	}
}

func (h *handlers) planRun(w http.ResponseWriter, r *http.Request) {
	var req planRunRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.TargetRate <= 0 || req.DurationSec <= 0 || req.WorkerCount <= 0 {
		writeError(w, http.StatusBadRequest, "target_rate, duration_sec and worker_count must be positive")
		return
	}
	total := int64(req.TargetRate * float64(req.DurationSec))
	if total <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "run has zero total messages")
		return
	}

	shards := worker.PlanShards(total, req.WorkerCount, req.TargetRate, req.Seed)
	resp := planRunResponse{
		Total:       total,
		WorkerCount: len(shards),
		Shards:      make([]planShard, len(shards)),
	}
	for i, s := range shards {
		resp.Shards[i] = planShard{
			ID:         s.ID,
			StartIndex: s.StartIndex,
			Count:      s.Count,
			Rate:       s.Rate,
			Seed:       s.Seed,
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *handlers) createRun(w http.ResponseWriter, r *http.Request) {
	var req createRunRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if msg := validateCreateRun(req); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	total := int64(req.TargetRate * float64(req.DurationSec))
	if total <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "run has zero total messages")
		return
	}

	id, err := newUUID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	rec := store.RunRecord{
		ID:          id,
		Name:        req.Name,
		MixID:       req.MixID,
		TargetRate:  req.TargetRate,
		DurationSec: req.DurationSec,
		WorkerCount: req.WorkerCount,
		Endpoints:   req.Endpoints,
		Seed:        req.Seed,
		State:       string(model.StatePending),
	}
	ctx := r.Context()
	if err := h.store.CreateRun(ctx, rec); err != nil {
		h.storeError(w, err)
		return
	}

	shards := worker.PlanShards(total, rec.WorkerCount, rec.TargetRate, rec.Seed)
	shardRecs := make([]store.ShardRecord, len(shards))
	for i, s := range shards {
		shardRecs[i] = store.ShardRecord{
			RunID:      rec.ID,
			ShardID:    s.ID,
			StartIndex: s.StartIndex,
			Count:      s.Count,
			Rate:       s.Rate,
			State:      string(model.StatePending),
		}
	}
	if err := h.store.InsertShards(ctx, shardRecs); err != nil {
		h.storeError(w, err)
		return
	}

	resp := map[string]any{"run": rec}
	if h.runs != nil {
		job, err := h.runs.Start(ctx, recordToModel(rec))
		if err != nil {
			_ = h.store.UpdateRunState(ctx, rec.ID, string(model.StateFailed))
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		if err := h.store.UpdateRunState(ctx, rec.ID, string(model.StateRunning)); err != nil {
			h.storeError(w, err)
			return
		}
		rec.State = string(model.StateRunning)
		resp["run"] = rec
		resp["job"] = job
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *handlers) listRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := h.store.ListRuns(r.Context())
	if err != nil {
		h.storeError(w, err)
		return
	}
	if runs == nil {
		runs = []store.RunRecord{}
	}
	writeJSON(w, http.StatusOK, runs)
}

func (h *handlers) getRun(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	rec, err := h.store.GetRun(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	shards, err := h.store.ListShards(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	if shards == nil {
		shards = []store.ShardRecord{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": rec, "shards": shards})
}

func (h *handlers) getRunStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	rec, err := h.store.GetRun(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	shards, err := h.store.ListShards(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	resp := runStatusResponse{
		ID:            rec.ID,
		State:         rec.State,
		TotalMessages: 0,
		Shards:        make([]statusShard, len(shards)),
	}
	for i, s := range shards {
		resp.TotalMessages += s.Count
		resp.Shards[i] = statusShard{
			ID:         s.ShardID,
			StartIndex: s.StartIndex,
			Count:      s.Count,
			Rate:       s.Rate,
			State:      s.State,
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// stoppableRunState reports whether a run may transition to STOPPED. Terminal
// states must not be regressed by a late stop request.
func stoppableRunState(state string) bool {
	switch model.RunState(state) {
	case model.StatePending, model.StateRunning, model.StateParsing:
		return true
	default:
		return false
	}
}

func (h *handlers) stopRun(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	rec, err := h.store.GetRun(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	if !stoppableRunState(rec.State) {
		writeError(w, http.StatusConflict, "run cannot be stopped in state "+rec.State)
		return
	}
	if h.runs != nil {
		if err := h.runs.Stop(ctx, recordToModel(rec)); err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	if err := h.store.UpdateRunState(ctx, rec.ID, string(model.StateStopped)); err != nil {
		h.storeError(w, err)
		return
	}
	rec.State = string(model.StateStopped)
	writeJSON(w, http.StatusOK, map[string]any{"run": rec})
}
