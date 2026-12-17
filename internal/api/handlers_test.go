package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/loadtest/internal/store"
)

type fakeStore struct {
	templates   map[string]store.TemplateRecord
	rules       map[string]store.RuleRecord
	mixes       map[string]store.MixRecord
	instruments []string
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		templates: map[string]store.TemplateRecord{},
		rules:     map[string]store.RuleRecord{},
		mixes:     map[string]store.MixRecord{},
	}
}

func (f *fakeStore) ListTemplates(context.Context) ([]store.TemplateRecord, error) {
	out := make([]store.TemplateRecord, 0, len(f.templates))
	for _, t := range f.templates {
		out = append(out, t)
	}
	return out, nil
}

func (f *fakeStore) GetTemplate(_ context.Context, id string) (store.TemplateRecord, error) {
	t, ok := f.templates[id]
	if !ok {
		return store.TemplateRecord{}, store.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) CreateTemplate(_ context.Context, t store.TemplateRecord) error {
	f.templates[t.ID] = t
	return nil
}

func (f *fakeStore) UpdateTemplate(_ context.Context, t store.TemplateRecord) error {
	if _, ok := f.templates[t.ID]; !ok {
		return store.ErrNotFound
	}
	f.templates[t.ID] = t
	return nil
}

func (f *fakeStore) DeleteTemplate(_ context.Context, id string) error {
	if _, ok := f.templates[id]; !ok {
		return store.ErrNotFound
	}
	delete(f.templates, id)
	return nil
}

func (f *fakeStore) CreateRule(_ context.Context, r store.RuleRecord) error {
	f.rules[r.ID] = r
	return nil
}

func (f *fakeStore) ListRules(_ context.Context, templateID string) ([]store.RuleRecord, error) {
	out := make([]store.RuleRecord, 0)
	for _, r := range f.rules {
		if r.TemplateID == templateID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeStore) UpdateRule(_ context.Context, r store.RuleRecord) error {
	if _, ok := f.rules[r.ID]; !ok {
		return store.ErrNotFound
	}
	f.rules[r.ID] = r
	return nil
}

func (f *fakeStore) DeleteRule(_ context.Context, id string) error {
	if _, ok := f.rules[id]; !ok {
		return store.ErrNotFound
	}
	delete(f.rules, id)
	return nil
}

func (f *fakeStore) CreateMix(_ context.Context, m store.MixRecord) error {
	f.mixes[m.ID] = m
	return nil
}

func (f *fakeStore) GetMix(_ context.Context, id string) (store.MixRecord, error) {
	m, ok := f.mixes[id]
	if !ok {
		return store.MixRecord{}, store.ErrNotFound
	}
	return m, nil
}

func (f *fakeStore) ListMixes(context.Context) ([]store.MixRecord, error) {
	out := make([]store.MixRecord, 0, len(f.mixes))
	for _, m := range f.mixes {
		out = append(out, m)
	}
	return out, nil
}

func (f *fakeStore) UpdateMix(_ context.Context, m store.MixRecord) error {
	if _, ok := f.mixes[m.ID]; !ok {
		return store.ErrNotFound
	}
	f.mixes[m.ID] = m
	return nil
}

func (f *fakeStore) DeleteMix(_ context.Context, id string) error {
	if _, ok := f.mixes[id]; !ok {
		return store.ErrNotFound
	}
	delete(f.mixes, id)
	return nil
}

func (f *fakeStore) ListInstruments(context.Context) ([]string, error) {
	if f.instruments == nil {
		return []string{}, nil
	}
	return f.instruments, nil
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return v
}

func TestTemplateCRUD(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates",
		`{"id":"t1","name":"first","protocol":"fix","body":"35=D"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q", ct)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/templates/t1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, body %s", rec.Code, rec.Body)
	}
	gotT := decode[store.TemplateRecord](t, rec)
	if gotT.Name != "first" {
		t.Fatalf("get name = %q", gotT.Name)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/templates", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body %s", rec.Code, rec.Body)
	}
	list := decode[[]store.TemplateRecord](t, rec)
	if len(list) != 1 || list[0].ID != "t1" {
		t.Fatalf("list = %+v", list)
	}

	rec = do(t, h, http.MethodPut, "/api/v1/templates/t1",
		`{"name":"renamed","protocol":"fix","body":"35=D"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body %s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodGet, "/api/v1/templates/t1", "")
	if gotT := decode[store.TemplateRecord](t, rec); gotT.Name != "renamed" {
		t.Fatalf("name after update = %q", gotT.Name)
	}

	rec = do(t, h, http.MethodDelete, "/api/v1/templates/t1", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body %s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodGet, "/api/v1/templates/t1", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestTemplateBadJSON(t *testing.T) {
	h := NewRouter(newFakeStore())
	rec := do(t, h, http.MethodPost, "/api/v1/templates", `{"id":`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestTemplateNotFound(t *testing.T) {
	h := NewRouter(newFakeStore())
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/templates/missing", ""},
		{http.MethodPut, "/api/v1/templates/missing", `{"name":"x","protocol":"fix","body":"35=D"}`},
		{http.MethodDelete, "/api/v1/templates/missing", ""},
	} {
		rec := do(t, h, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s status = %d, body %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

func TestRuleCreateList(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/rules",
		`{"id":"r1","template_id":"t1","field":"ClOrdID","type":"seq","params":{"prefix":"X"}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/templates/t1/rules", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body %s", rec.Code, rec.Body)
	}
	rules := decode[[]store.RuleRecord](t, rec)
	if len(rules) != 1 || rules[0].Field != "ClOrdID" || rules[0].Type != "seq" {
		t.Fatalf("rules = %+v", rules)
	}

	rec = do(t, h, http.MethodPut, "/api/v1/rules/r1",
		`{"template_id":"t1","field":"OrderID","type":"choice","params":{"values":["A"]}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body %s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodDelete, "/api/v1/rules/r1", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestMixCreateGet(t *testing.T) {
	h := NewRouter(newFakeStore())

	rec := do(t, h, http.MethodPost, "/api/v1/mixes",
		`{"id":"m1","name":"mix","items":[{"template_id":"t1","weight":2},{"template_id":"t2","weight":1}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/mixes/m1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, body %s", rec.Code, rec.Body)
	}
	mix := decode[store.MixRecord](t, rec)
	if mix.Name != "mix" || len(mix.Items) != 2 || mix.Items[0].Weight != 2 {
		t.Fatalf("mix = %+v", mix)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/mixes", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body %s", rec.Code, rec.Body)
	}
	if mixes := decode[[]store.MixRecord](t, rec); len(mixes) != 1 {
		t.Fatalf("mixes = %+v", mixes)
	}
}

func validTemplate() store.TemplateRecord {
	return store.TemplateRecord{
		ID:       "t1",
		Name:     "valid",
		Protocol: "fix",
		Body:     "35=D\x0111=ORD{ClOrdID}\x0155={Symbol}\x01",
	}
}

func TestValidateSuccess(t *testing.T) {
	fs := newFakeStore()
	fs.templates["t1"] = validTemplate()
	fs.rules["r1"] = store.RuleRecord{
		ID: "r1", TemplateID: "t1", Field: "ClOrdID", Type: "seq",
		Params: map[string]any{"prefix": "X", "start": float64(1), "step": float64(1)},
	}
	fs.rules["r2"] = store.RuleRecord{
		ID: "r2", TemplateID: "t1", Field: "Symbol", Type: "choice",
		Params: map[string]any{"values": []any{"AAPL", "MSFT"}},
	}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates/t1/validate", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	body := decode[struct {
		Valid  bool   `json:"valid"`
		Sample string `json:"sample"`
	}](t, rec)
	if !body.Valid {
		t.Fatalf("valid = false")
	}
	if body.Sample == "" {
		t.Fatal("empty sample")
	}
}

func TestValidateUnmatchedPlaceholder(t *testing.T) {
	fs := newFakeStore()
	fs.templates["t1"] = store.TemplateRecord{
		ID: "t1", Name: "bad", Protocol: "fix", Body: "35=D\x0111={Missing}\x01",
	}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates/t1/validate", "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	body := decode[struct {
		Valid bool   `json:"valid"`
		Error string `json:"error"`
	}](t, rec)
	if body.Valid || body.Error == "" {
		t.Fatalf("body = %+v", body)
	}
}

func TestValidateBadProtocol(t *testing.T) {
	fs := newFakeStore()
	fs.templates["t1"] = store.TemplateRecord{
		ID: "t1", Name: "bad", Protocol: "xml", Body: "35=D",
	}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates/t1/validate", "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestValidateNotFound(t *testing.T) {
	h := NewRouter(newFakeStore())
	rec := do(t, h, http.MethodPost, "/api/v1/templates/missing/validate", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestListInstruments(t *testing.T) {
	fs := newFakeStore()
	fs.instruments = []string{"AAPL", "MSFT"}
	h := NewRouter(fs)
	rec := do(t, h, http.MethodGet, "/api/v1/instruments", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if got := decode[[]string](t, rec); len(got) != 2 || got[0] != "AAPL" {
		t.Fatalf("instruments = %+v", got)
	}
}
