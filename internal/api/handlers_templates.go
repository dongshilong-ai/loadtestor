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
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return false
	}
	return true
}

func (h *handlers) createTemplate(w http.ResponseWriter, r *http.Request) {
	var t store.TemplateRecord
	if !decodeJSON(w, r, &t) {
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
	t, err := h.store.GetTemplate(r.Context(), r.PathValue("id"))
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) updateTemplate(w http.ResponseWriter, r *http.Request) {
	var t store.TemplateRecord
	if !decodeJSON(w, r, &t) {
		return
	}
	t.ID = r.PathValue("id")
	if err := h.store.UpdateTemplate(r.Context(), t); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DeleteTemplate(r.Context(), r.PathValue("id")); err != nil {
		h.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) createRule(w http.ResponseWriter, r *http.Request) {
	var rule store.RuleRecord
	if !decodeJSON(w, r, &rule) {
		return
	}
	if err := h.store.CreateRule(r.Context(), rule); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (h *handlers) listRules(w http.ResponseWriter, r *http.Request) {
	rules, err := h.store.ListRules(r.Context(), r.PathValue("id"))
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rules)
}

func (h *handlers) updateRule(w http.ResponseWriter, r *http.Request) {
	var rule store.RuleRecord
	if !decodeJSON(w, r, &rule) {
		return
	}
	rule.ID = r.PathValue("id")
	if err := h.store.UpdateRule(r.Context(), rule); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (h *handlers) deleteRule(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DeleteRule(r.Context(), r.PathValue("id")); err != nil {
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
	mix, err := h.store.GetMix(r.Context(), r.PathValue("id"))
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mix)
}

func (h *handlers) updateMix(w http.ResponseWriter, r *http.Request) {
	var mix store.MixRecord
	if !decodeJSON(w, r, &mix) {
		return
	}
	mix.ID = r.PathValue("id")
	if err := h.store.UpdateMix(r.Context(), mix); err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mix)
}

func (h *handlers) deleteMix(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DeleteMix(r.Context(), r.PathValue("id")); err != nil {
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
	id := r.PathValue("id")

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

	sample, err := generate.Render(tmpl, byField, generate.Context{Seed: 0, Index: 0}, nil)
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
