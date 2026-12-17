package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"example.com/loadtest/internal/adapter"
	"example.com/loadtest/internal/generate"
	"example.com/loadtest/internal/model"
	"example.com/loadtest/internal/store"
)

type handlers struct {
	store Store
	runs  RunService
}

type errorBody struct {
	Error string `json:"error"`
}

type validationResponse struct {
	Valid  bool   `json:"valid"`
	Sample string `json:"sample,omitempty"`
	Error  string `json:"error,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorBody{Error: msg})
}

func (h *handlers) storeError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	writeError(w, http.StatusInternalServerError, "internal error")
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return false
	}
	return true
}

// pathID validates the {id} path parameter and writes a 400 response when it is
// not a UUID. The second return value reports whether the handler may continue.
func (h *handlers) pathID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !isValidUUID(id) {
		writeError(w, http.StatusBadRequest, "invalid id")
		return "", false
	}
	return id, true
}

// ensureID generates a UUID when the request omitted one, and rejects invalid
// client-supplied IDs.
func ensureID(w http.ResponseWriter, id *string) bool {
	if *id == "" {
		generated, err := newUUID()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal error")
			return false
		}
		*id = generated
		return true
	}
	if !isValidUUID(*id) {
		writeError(w, http.StatusBadRequest, "invalid id")
		return false
	}
	return true
}

func validateTemplate(t store.TemplateRecord) string {
	if t.Name == "" {
		return "name is required"
	}
	if t.Protocol != "fix" && t.Protocol != "lme" {
		return "protocol must be fix or lme"
	}
	if t.Body == "" {
		return "body is required"
	}
	return ""
}

func validateRule(r store.RuleRecord) string {
	if !isValidUUID(r.TemplateID) {
		return "template_id is required and must be a valid UUID"
	}
	if r.Field == "" {
		return "field is required"
	}
	if r.Type == "" {
		return "type is required"
	}
	return ""
}

func validateMix(m store.MixRecord) string {
	if m.Name == "" {
		return "name is required"
	}
	return ""
}

func (h *handlers) createTemplate(w http.ResponseWriter, r *http.Request) {
	var t store.TemplateRecord
	if !decodeJSON(w, r, &t) {
		return
	}
	if !ensureID(w, &t.ID) {
		return
	}
	if msg := validateTemplate(t); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := h.store.CreateTemplate(r.Context(), t); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (h *handlers) listTemplates(w http.ResponseWriter, r *http.Request) {
	templates, err := h.store.ListTemplates(r.Context())
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, templates)
}

func (h *handlers) getTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	t, err := h.store.GetTemplate(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) updateTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var t store.TemplateRecord
	if !decodeJSON(w, r, &t) {
		return
	}
	t.ID = id
	if msg := validateTemplate(t); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := h.store.UpdateTemplate(r.Context(), t); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteTemplate(r.Context(), id); err != nil {
		h.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// templateExists verifies the referenced template exists, writing a 404 when it
// does not. The second return value reports whether the handler may continue.
func (h *handlers) templateExists(w http.ResponseWriter, r *http.Request, templateID string) bool {
	_, err := h.store.GetTemplate(r.Context(), templateID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "template not found")
			return false
		}
		h.storeError(w, err)
		return false
	}
	return true
}

func (h *handlers) createRule(w http.ResponseWriter, r *http.Request) {
	var rule store.RuleRecord
	if !decodeJSON(w, r, &rule) {
		return
	}
	if !ensureID(w, &rule.ID) {
		return
	}
	if msg := validateRule(rule); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if !h.templateExists(w, r, rule.TemplateID) {
		return
	}
	if err := h.store.CreateRule(r.Context(), rule); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (h *handlers) listRules(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	rules, err := h.store.ListRules(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rules)
}

func (h *handlers) updateRule(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var rule store.RuleRecord
	if !decodeJSON(w, r, &rule) {
		return
	}
	rule.ID = id
	if msg := validateRule(rule); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if !h.templateExists(w, r, rule.TemplateID) {
		return
	}
	if err := h.store.UpdateRule(r.Context(), rule); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (h *handlers) deleteRule(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteRule(r.Context(), id); err != nil {
		h.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) createMix(w http.ResponseWriter, r *http.Request) {
	var mix store.MixRecord
	if !decodeJSON(w, r, &mix) {
		return
	}
	if !ensureID(w, &mix.ID) {
		return
	}
	if msg := validateMix(mix); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := h.store.CreateMix(r.Context(), mix); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, mix)
}

func (h *handlers) listMixes(w http.ResponseWriter, r *http.Request) {
	mixes, err := h.store.ListMixes(r.Context())
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mixes)
}

func (h *handlers) getMix(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	mix, err := h.store.GetMix(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mix)
}

func (h *handlers) updateMix(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var mix store.MixRecord
	if !decodeJSON(w, r, &mix) {
		return
	}
	mix.ID = id
	if msg := validateMix(mix); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := h.store.UpdateMix(r.Context(), mix); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mix)
}

func (h *handlers) deleteMix(w http.ResponseWriter, r *http.Request) {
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

func (h *handlers) listInstruments(w http.ResponseWriter, r *http.Request) {
	instruments, err := h.store.ListInstruments(r.Context())
	if err != nil {
		h.storeError(w, err)
		return
	}
	if instruments == nil {
		instruments = []string{}
	}
	writeJSON(w, http.StatusOK, instruments)
}

func (h *handlers) validateTemplate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}

	t, err := h.store.GetTemplate(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	rules, err := h.store.ListRules(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	catalog, err := h.store.GetInstrumentCatalog(ctx)
	if err != nil {
		h.storeError(w, err)
		return
	}

	tmpl := model.Template{ID: t.ID, Name: t.Name, Protocol: t.Protocol, Body: t.Body}
	byField := make(map[string]model.Rule, len(rules))
	for _, rr := range rules {
		byField[rr.Field] = model.Rule{
			ID:         rr.ID,
			TemplateID: rr.TemplateID,
			Field:      rr.Field,
			Type:       rr.Type,
			Params:     rr.Params,
		}
	}

	sample, err := generate.Render(tmpl, byField, generate.Context{Seed: 0, Index: 0}, catalog)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, validationResponse{Error: err.Error()})
		return
	}
	if err := adapter.Validate(tmpl.Protocol, sample); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, validationResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, validationResponse{Valid: true, Sample: sample})
}
