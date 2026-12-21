package api

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/loadtest/internal/sessiontest"
	"example.com/loadtest/internal/store"
)

const (
	maxUserImportBytes = 2 << 20
	maxUserImportRows  = 5000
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
	RunID    string `json:"run_id"`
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

type importUserError struct {
	Row   int    `json:"row"`
	Error string `json:"error"`
}

type importUsersResponse struct {
	Imported int               `json:"imported"`
	Failed   int               `json:"failed"`
	Errors   []importUserError `json:"errors"`
}

func validEndpoint(raw string) bool {
	host, portRaw, err := net.SplitHostPort(strings.TrimSpace(raw))
	if err != nil || host == "" {
		return false
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil || port < 1 || port > 65535 {
		return false
	}
	return true
}

func parseEnabled(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "0", "false", "no", "n":
		return false
	default:
		return true
	}
}

// importHeaderMap indexes a header row by lower-cased column name. It reports
// whether the row is a header, which requires both "name" and "endpoint".
func importHeaderMap(row []string) (map[string]int, bool) {
	idx := make(map[string]int, len(row))
	for i, cell := range row {
		name := strings.ToLower(strings.TrimSpace(cell))
		if _, ok := idx[name]; !ok {
			idx[name] = i
		}
	}
	_, hasName := idx["name"]
	_, hasEndpoint := idx["endpoint"]
	return idx, hasName && hasEndpoint
}

func importUserFromRow(row []string, header map[string]int, hasHeader bool) (store.WorkerUser, string) {
	cell := func(i int) string {
		if i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	byName := func(name string) string {
		i, ok := header[name]
		if !ok {
			return ""
		}
		return cell(i)
	}

	var name, endpoint, protocol, password, sender, target, enabledRaw string
	if hasHeader {
		name, endpoint, protocol, password = byName("name"), byName("endpoint"), byName("protocol"), byName("password")
		sender, target, enabledRaw = byName("sender_comp_id"), byName("target_comp_id"), byName("enabled")
	} else {
		name, endpoint, protocol, password = cell(0), cell(1), cell(2), cell(3)
		sender, target, enabledRaw = cell(4), cell(5), cell(6)
	}

	if name == "" {
		return store.WorkerUser{}, "name is required"
	}
	if !validEndpoint(endpoint) {
		return store.WorkerUser{}, "endpoint must be host:port"
	}
	protocol, ok := store.NormalizeUserProtocol(protocol)
	if !ok {
		return store.WorkerUser{}, "protocol must be fix or bin"
	}
	if password == "" {
		return store.WorkerUser{}, "password is required"
	}
	id, err := newUUID()
	if err != nil {
		return store.WorkerUser{}, "could not generate id"
	}
	return store.WorkerUser{
		ID:           id,
		Name:         name,
		Endpoint:     endpoint,
		Protocol:     protocol,
		Password:     password,
		SenderCompID: sender,
		TargetCompID: target,
		Enabled:      parseEnabled(enabledRaw),
		Status:       "AVAILABLE",
	}, ""
}

func (h *handlers) importWorkerUsers(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUserImportBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "csv body exceeds 2MB")
			return
		}
		writeError(w, http.StatusBadRequest, "read csv: "+err.Error())
		return
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	var records [][]string
	var lines []int
	for {
		rec, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "parse csv: "+err.Error())
			return
		}
		line, _ := reader.FieldPos(0)
		records = append(records, rec)
		lines = append(lines, line)
	}

	resp := importUsersResponse{Errors: []importUserError{}}
	if len(records) == 0 {
		writeJSON(w, http.StatusOK, resp)
		return
	}

	header, hasHeader := importHeaderMap(records[0])
	start := 0
	if hasHeader {
		start = 1
	}
	dataRows := records[start:]
	if len(dataRows) > maxUserImportRows {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("too many rows: %d (max %d)", len(dataRows), maxUserImportRows))
		return
	}

	valid := make([]store.WorkerUser, 0, len(dataRows))
	for i, row := range dataRows {
		u, msg := importUserFromRow(row, header, hasHeader)
		if msg != "" {
			resp.Failed++
			resp.Errors = append(resp.Errors, importUserError{Row: lines[start+i], Error: msg})
			continue
		}
		valid = append(valid, u)
	}

	if len(valid) > 0 {
		if err := h.store.CreateUsers(r.Context(), valid); err != nil {
			h.storeError(w, err)
			return
		}
	}
	resp.Imported = len(valid)
	writeJSON(w, http.StatusOK, resp)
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
	u, found, err := h.store.ClaimUser(r.Context(), strings.TrimSpace(req.RunID), protocol, workerID, workerUserLease)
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

// runUserTest is a seam so the bulk-test handler can be exercised without a
// live endpoint.
var runUserTest = sessiontest.Test

type userTestResult struct {
	UserID   string             `json:"user_id"`
	Name     string             `json:"name"`
	Protocol string             `json:"protocol"`
	OK       bool               `json:"ok"`
	Steps    []sessiontest.Step `json:"steps"`
}

type testAllUsersResponse struct {
	Total   int              `json:"total"`
	Passed  int              `json:"passed"`
	Failed  int              `json:"failed"`
	Results []userTestResult `json:"results"`
}

// testAllWorkerUsers validates every configured user's connectivity, login and
// logoff (bounded concurrency) and returns per-user results.
func (h *handlers) testAllWorkerUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.store.ListUsers(r.Context())
	if err != nil {
		h.storeError(w, err)
		return
	}
	results := make([]userTestResult, len(users))
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup
	for i, u := range users {
		wg.Add(1)
		go func(i int, u store.WorkerUser) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			steps := runUserTest(r.Context(), sessiontest.Target{
				Name:         u.Name,
				Endpoint:     u.Endpoint,
				Protocol:     u.Protocol,
				Password:     u.Password,
				SenderCompID: u.SenderCompID,
				TargetCompID: u.TargetCompID,
			}, 5*time.Second)
			ok := true
			for _, s := range steps {
				if s.Status == "fail" {
					ok = false
					break
				}
			}
			results[i] = userTestResult{UserID: u.ID, Name: u.Name, Protocol: u.Protocol, OK: ok, Steps: steps}
		}(i, u)
	}
	wg.Wait()

	resp := testAllUsersResponse{Total: len(users), Results: results}
	for _, res := range results {
		if res.OK {
			resp.Passed++
		} else {
			resp.Failed++
		}
	}
	writeJSON(w, http.StatusOK, resp)
}
