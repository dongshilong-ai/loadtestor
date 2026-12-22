package api

import (
	"errors"
	"net/http"
	"strings"

	"example.com/loadtest/internal/generate"
	"example.com/loadtest/internal/model"
	"example.com/loadtest/internal/store"
)

const (
	defaultPreviewCount = 12
	maxPreviewCount     = 100
)

type previewRequest struct {
	Count      int   `json:"count"`
	StartIndex int64 `json:"start_index"`
	Seed       int64 `json:"seed"`
}

type previewMessage struct {
	Index        int64  `json:"index"`
	TemplateID   string `json:"template_id"`
	TemplateName string `json:"template_name"`
	ClOrdID      string `json:"clord_id"`
	OrigClOrdID  string `json:"orig_clord_id"`
	Raw          string `json:"raw"`
}

type previewResponse struct {
	PlanID     string           `json:"plan_id"`
	Seed       int64            `json:"seed"`
	StartIndex int64            `json:"start_index"`
	Messages   []previewMessage `json:"messages"`
}

// previewPlan renders a short consecutive sequence from a plan so the
// inter-message references (OrigClOrdID -> a prior ClOrdID) are visible.
func (h *handlers) previewPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var req previewRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Count <= 0 {
		req.Count = defaultPreviewCount
	}
	if req.Count > maxPreviewCount {
		req.Count = maxPreviewCount
	}
	if req.StartIndex < 0 {
		req.StartIndex = 0
	}

	ctx := r.Context()
	mixRec, err := h.store.GetMix(ctx, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	mix := model.Mix{ID: mixRec.ID, Name: mixRec.Name, Items: mixRec.Items}
	if len(mix.Items) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "plan has no templates")
		return
	}

	templates := map[string]model.Template{}
	rulesBy := map[string]map[string]model.Rule{}
	for _, it := range mix.Items {
		if _, seen := templates[it.TemplateID]; seen {
			continue
		}
		tr, err := h.store.GetTemplate(ctx, it.TemplateID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "template not found")
				return
			}
			h.storeError(w, err)
			return
		}
		templates[tr.ID] = model.Template{ID: tr.ID, Name: tr.Name, Protocol: tr.Protocol, Body: tr.Body}
		rrs, err := h.store.ListRules(ctx, it.TemplateID)
		if err != nil {
			h.storeError(w, err)
			return
		}
		rm := map[string]model.Rule{}
		for _, rr := range rrs {
			rm[rr.Field] = model.Rule{ID: rr.ID, TemplateID: rr.TemplateID, Field: rr.Field, Type: rr.Type, Params: rr.Params}
		}
		rulesBy[it.TemplateID] = rm
	}
	cat, _ := h.store.GetInstrumentCatalog(ctx)
	catalog := generate.Catalog(cat)
	resolver := generate.NewMixResolver(mix, templates, rulesBy, catalog, req.Seed, 0, req.StartIndex)

	resp := previewResponse{
		PlanID:     mix.ID,
		Seed:       req.Seed,
		StartIndex: req.StartIndex,
		Messages:   make([]previewMessage, 0, req.Count),
	}
	for i := 0; i < req.Count; i++ {
		index := req.StartIndex + int64(i)
		c := generate.Context{Seed: req.Seed, Shard: 0, Index: index, Ref: resolver, AllowFallback: true}
		tid, err := generate.SelectTemplate(mix, c)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		tmpl, ok := templates[tid]
		if !ok {
			writeError(w, http.StatusUnprocessableEntity, "template not found in plan")
			return
		}
		raw, err := generate.Render(tmpl, rulesBy[tid], c, catalog)
		if err != nil {
			if errors.Is(err, generate.ErrNoReference) {
				continue
			}
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		cl, orig := extractFIXRefs(raw)
		resp.Messages = append(resp.Messages, previewMessage{
			Index:        index,
			TemplateID:   tid,
			TemplateName: tmpl.Name,
			ClOrdID:      cl,
			OrigClOrdID:  orig,
			Raw:          raw,
		})
	}
	writeJSON(w, http.StatusOK, resp)
}

// extractFIXRefs pulls ClOrdID (tag 11) and OrigClOrdID (tag 41) from a FIX
// message. It accepts SOH-delimited bodies (and tolerates '|' for previews).
func extractFIXRefs(raw string) (clord, orig string) {
	sep := "\x01"
	if !strings.Contains(raw, sep) {
		sep = "|"
	}
	for _, field := range strings.Split(raw, sep) {
		kv := strings.SplitN(field, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "11":
			clord = kv[1]
		case "41":
			orig = kv[1]
		}
	}
	return clord, orig
}
