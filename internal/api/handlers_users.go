package api

import (
	"net/http"
	"strings"
	"time"

	"example.com/loadtest/internal/sessiontest"
	"example.com/loadtest/internal/store"
)

const workerUserLease = 30 * time.Minute

// UserView is the credential representation returned by list/get/create/update.
// It never includes the password.
type UserView struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Endpoint       string     `json:"endpoint"`
	Protocol       string     `json:"protocol"`
	SenderCompID   string     `json:"sender_comp_id"`
	TargetCompID   string     `json:"target_comp_id"`
	Enabled        bool       `json:"enabled"`
	Status         string     `json:"status"`
	InUseBy        string     `json:"in_use_by"`
	LeaseExpiresAt *time.Time `json:"lease_expires_at,omitempty"`
	HasPassword    bool       `json:"has_password"`
}

// ClaimedUser is returned by the claim endpoint and includes the password so
// the worker can open the session.
type ClaimedUser struct {
	UserView
	Password string `json:"password"`
}

type createUserRequest struct {
	Name         string `json:"name"`
	Endpoint     string `json:"endpoint"`
	Protocol     string `json:"protocol"`
	Password     string `json:"password"`
	SenderCompID string `json:"sender_comp_id"`
	TargetCompID string `json:"target_comp_id"`
	Enabled      *bool  `json:"enabled"`
}

type updateUserRequest struct {
	Name         string `json:"name"`
	Endpoint     string `json:"endpoint"`
	Protocol     string `json:"protocol"`
	Password     string `json:"password"`
	SenderCompID string `json:"sender_comp_id"`
	TargetCompID string `json:"target_comp_id"`
	Enabled      *bool  `json:"enabled"`
}

type claimUserRequest struct {
	Protocol string `json:"protocol"`
	WorkerID string `json:"worker_id"`
}

type releaseUserRequest struct {
	WorkerID string `json:"worker_id"`
}

func userViewOf(u store.WorkerUser) UserView {
	return UserView{
		ID:             u.ID,
		Name:           u.Name,
		Endpoint:       u.Endpoint,
		Protocol:       u.Protocol,
		SenderCompID:   u.SenderCompID,
		TargetCompID:   u.TargetCompID,
		Enabled:        u.Enabled,
		Status:         u.Status,
		InUseBy:        u.InUseBy,
		LeaseExpiresAt: u.LeaseExpiresAt,
		HasPassword:    u.Password != "",
	}
}

func validateUserFields(name, endpoint, protocol string, requirePassword bool, password string) (string, string) {
	if strings.TrimSpace(name) == "" {
		return "", "name is required"
	}
	if strings.TrimSpace(endpoint) == "" {
		return "", "endpoint is required"
	}
	p, ok := store.NormalizeUserProtocol(protocol)
	if !ok {
		return "", "protocol must be fix or bin"
	}
	if requirePassword && password == "" {
		return "", "password is required"
	}
	return p, ""
}

func (h *handlers) listWorkerUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.store.ListUsers(r.Context())
	if err != nil {
		h.storeError(w, err)
		return
	}
	views := make([]UserView, len(users))
	for i, u := range users {
		views[i] = userViewOf(u)
	}
	writeJSON(w, http.StatusOK, views)
}

func (h *handlers) createWorkerUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	protocol, msg := validateUserFields(req.Name, req.Endpoint, req.Protocol, true, req.Password)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	id, err := newUUID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	rec := store.WorkerUser{
		ID:           id,
		Name:         req.Name,
		Endpoint:     req.Endpoint,
		Protocol:     protocol,
		Password:     req.Password,
		SenderCompID: req.SenderCompID,
		TargetCompID: req.TargetCompID,
		Enabled:      enabled,
		Status:       "AVAILABLE",
	}
	if err := h.store.CreateUser(r.Context(), rec); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, userViewOf(rec))
}

func (h *handlers) getWorkerUser(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	u, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, userViewOf(u))
}

func (h *handlers) updateWorkerUser(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var req updateUserRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	protocol, msg := validateUserFields(req.Name, req.Endpoint, req.Protocol, false, req.Password)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	ctx := r.Context()
	rec, err := h.store.GetUser(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	rec.Name = req.Name
	rec.Endpoint = req.Endpoint
	rec.Protocol = protocol
	rec.Password = req.Password
	rec.SenderCompID = req.SenderCompID
	rec.TargetCompID = req.TargetCompID
	if req.Enabled != nil {
		rec.Enabled = *req.Enabled
	}
	if err := h.store.UpdateUser(ctx, rec); err != nil {
		h.storeError(w, err)
		return
	}
	updated, err := h.store.GetUser(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, userViewOf(updated))
}

func (h *handlers) deleteWorkerUser(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteUser(r.Context(), id); err != nil {
		h.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) claimWorkerUser(w http.ResponseWriter, r *http.Request) {
	var req claimUserRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	workerID := strings.TrimSpace(req.WorkerID)
	if workerID == "" {
		writeError(w, http.StatusBadRequest, "worker_id is required")
		return
	}
	protocol, ok := store.NormalizeUserProtocol(req.Protocol)
	if !ok {
		writeError(w, http.StatusBadRequest, "protocol must be fix or bin")
		return
	}
	u, found, err := h.store.ClaimUser(r.Context(), protocol, workerID, workerUserLease)
	if err != nil {
		h.storeError(w, err)
		return
	}
	if !found {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, ClaimedUser{UserView: userViewOf(u), Password: u.Password})
}

func (h *handlers) releaseWorkerUser(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var req releaseUserRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	workerID := strings.TrimSpace(req.WorkerID)
	if workerID == "" {
		writeError(w, http.StatusBadRequest, "worker_id is required")
		return
	}
	if err := h.store.ReleaseUser(r.Context(), id, workerID); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "AVAILABLE"})
}

func (h *handlers) testWorkerUser(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	u, err := h.store.GetUser(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	steps := sessiontest.Test(r.Context(), sessiontest.Target{
		Name:         u.Name,
		Endpoint:     u.Endpoint,
		Protocol:     u.Protocol,
		Password:     u.Password,
		SenderCompID: u.SenderCompID,
		TargetCompID: u.TargetCompID,
	}, 5*time.Second)
	ok = true
	for _, s := range steps {
		if s.Status == "fail" {
			ok = false
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "steps": steps})
}
