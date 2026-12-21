package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"example.com/loadtest/internal/store"
)

const (
	tmplID    = "11111111-1111-4111-8111-111111111111"
	tmplID2   = "11111111-2222-4222-8222-222222222222"
	ruleID    = "22222222-2222-4222-8222-222222222222"
	ruleID2   = "22222222-3333-4333-8333-333333333333"
	mixID     = "33333333-3333-4333-8333-333333333333"
	missingID = "44444444-4444-4444-8444-444444444444"
)

type fakeStore struct {
	templates   map[string]store.TemplateRecord
	rules       map[string]store.RuleRecord
	mixes       map[string]store.MixRecord
	instruments []string
	catalogs    map[string]map[string]any
	runs        map[string]store.RunRecord
	shards      map[string][]store.ShardRecord
	sliceMu     sync.Mutex
	slices      map[string][]store.SliceRecord
	sliceSeq    int64
	stats       map[string]store.RunStats
	protoStats  map[string]map[string]store.ProtocolStats
	events      map[string][]store.EventRecord
	eventSeq    int64
	users       map[string]store.WorkerUser
	runUsers    map[string][]string
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		templates:  map[string]store.TemplateRecord{},
		rules:      map[string]store.RuleRecord{},
		mixes:      map[string]store.MixRecord{},
		runs:       map[string]store.RunRecord{},
		shards:     map[string][]store.ShardRecord{},
		slices:     map[string][]store.SliceRecord{},
		stats:      map[string]store.RunStats{},
		protoStats: map[string]map[string]store.ProtocolStats{},
		events:     map[string][]store.EventRecord{},
		users:      map[string]store.WorkerUser{},
		runUsers:   map[string][]string{},
	}
}

func (f *fakeStore) AddRunUsers(_ context.Context, runID string, userIDs []string) error {
	seen := make(map[string]bool, len(f.runUsers[runID]))
	for _, id := range f.runUsers[runID] {
		seen[id] = true
	}
	for _, id := range userIDs {
		if seen[id] {
			continue
		}
		if _, ok := f.users[id]; !ok {
			continue
		}
		f.runUsers[runID] = append(f.runUsers[runID], id)
		seen[id] = true
	}
	return nil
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

func (f *fakeStore) GetInstrumentCatalog(context.Context) (map[string]map[string]any, error) {
	if f.catalogs == nil {
		return map[string]map[string]any{}, nil
	}
	return f.catalogs, nil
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

func isUUIDv4Shape(s string) bool {
	parts := strings.Split(s, "-")
	if len(parts) != 5 {
		return false
	}
	lens := []int{8, 4, 4, 4, 12}
	for i, p := range parts {
		if len(p) != lens[i] {
			return false
		}
		for _, c := range p {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				return false
			}
		}
	}
	return parts[2][0] == '4'
}

func TestTemplateCRUD(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates",
		`{"id":"`+tmplID+`","name":"first","protocol":"fix","body":"35=D"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q", ct)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/templates/"+tmplID, "")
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
	if len(list) != 1 || list[0].ID != tmplID {
		t.Fatalf("list = %+v", list)
	}

	rec = do(t, h, http.MethodPut, "/api/v1/templates/"+tmplID,
		`{"name":"renamed","protocol":"fix","body":"35=D"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body %s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodGet, "/api/v1/templates/"+tmplID, "")
	if gotT := decode[store.TemplateRecord](t, rec); gotT.Name != "renamed" {
		t.Fatalf("name after update = %q", gotT.Name)
	}

	rec = do(t, h, http.MethodDelete, "/api/v1/templates/"+tmplID, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body %s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodGet, "/api/v1/templates/"+tmplID, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestTemplateCreateGeneratesID(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates",
		`{"name":"gen","protocol":"fix","body":"35=D"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body)
	}
	got := decode[store.TemplateRecord](t, rec)
	if !isUUIDv4Shape(got.ID) {
		t.Fatalf("generated id %q is not a UUIDv4", got.ID)
	}
	if _, ok := fs.templates[got.ID]; !ok {
		t.Fatalf("generated id %q not persisted", got.ID)
	}
}

func TestTemplateCreateInvalidID(t *testing.T) {
	h := NewRouter(newFakeStore())
	rec := do(t, h, http.MethodPost, "/api/v1/templates",
		`{"id":"not-a-uuid","name":"n","protocol":"fix","body":"35=D"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestTemplateMissingRequiredFields(t *testing.T) {
	h := NewRouter(newFakeStore())
	for _, body := range []string{
		`{"name":"n","protocol":"fix"}`,
		`{"protocol":"fix","body":"35=D"}`,
		`{"name":"n","body":"35=D"}`,
		`{"name":"n","protocol":"xml","body":"35=D"}`,
	} {
		rec := do(t, h, http.MethodPost, "/api/v1/templates", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d, body %s", body, rec.Code, rec.Body)
		}
	}
}

func TestInvalidUUIDPath(t *testing.T) {
	h := NewRouter(newFakeStore())
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/templates/not-a-uuid", ""},
		{http.MethodPut, "/api/v1/templates/not-a-uuid", `{"name":"x","protocol":"fix","body":"35=D"}`},
		{http.MethodDelete, "/api/v1/templates/not-a-uuid", ""},
		{http.MethodGet, "/api/v1/templates/not-a-uuid/rules", ""},
		{http.MethodPost, "/api/v1/templates/not-a-uuid/validate", ""},
	} {
		rec := do(t, h, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s %s status = %d, body %s", tc.method, tc.path, rec.Code, rec.Body)
		}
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
		{http.MethodGet, "/api/v1/templates/" + missingID, ""},
		{http.MethodPut, "/api/v1/templates/" + missingID, `{"name":"x","protocol":"fix","body":"35=D"}`},
		{http.MethodDelete, "/api/v1/templates/" + missingID, ""},
	} {
		rec := do(t, h, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s status = %d, body %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

func TestRuleCreateList(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{ID: tmplID, Name: "t", Protocol: "fix", Body: "35=D"}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/rules",
		`{"id":"`+ruleID+`","template_id":"`+tmplID+`","field":"ClOrdID","type":"seq","params":{"prefix":"X"}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/templates/"+tmplID+"/rules", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body %s", rec.Code, rec.Body)
	}
	rules := decode[[]store.RuleRecord](t, rec)
	if len(rules) != 1 || rules[0].Field != "ClOrdID" || rules[0].Type != "seq" {
		t.Fatalf("rules = %+v", rules)
	}

	rec = do(t, h, http.MethodPut, "/api/v1/rules/"+ruleID,
		`{"template_id":"`+tmplID+`","field":"OrderID","type":"choice","params":{"values":["A"]}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body %s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodDelete, "/api/v1/rules/"+ruleID, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestRuleMissingTemplate(t *testing.T) {
	h := NewRouter(newFakeStore())
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/rules",
			`{"template_id":"` + missingID + `","field":"F","type":"seq","params":{}}`},
		{http.MethodPut, "/api/v1/rules/" + ruleID,
			`{"template_id":"` + missingID + `","field":"F","type":"seq","params":{}}`},
	} {
		rec := do(t, h, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s status = %d, body %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

func TestRuleCreateInvalid(t *testing.T) {
	h := NewRouter(newFakeStore())
	for _, body := range []string{
		`{"field":"F","type":"seq"}`,
		`{"template_id":"not-a-uuid","field":"F","type":"seq"}`,
		`{"template_id":"` + tmplID + `","type":"seq"}`,
		`{"template_id":"` + tmplID + `","field":"F"}`,
	} {
		rec := do(t, h, http.MethodPost, "/api/v1/rules", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d, body %s", body, rec.Code, rec.Body)
		}
	}
}

func TestMixCreateGet(t *testing.T) {
	h := NewRouter(newFakeStore())

	rec := do(t, h, http.MethodPost, "/api/v1/mixes",
		`{"id":"`+mixID+`","name":"mix","items":[{"template_id":"`+tmplID+`","weight":2},{"template_id":"`+tmplID2+`","weight":1}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/mixes/"+mixID, "")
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

func TestMixCreateMissingName(t *testing.T) {
	h := NewRouter(newFakeStore())
	rec := do(t, h, http.MethodPost, "/api/v1/mixes", `{"items":[]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func validTemplate() store.TemplateRecord {
	return store.TemplateRecord{
		ID:       tmplID,
		Name:     "valid",
		Protocol: "fix",
		Body:     "35=D\x0111=ORD{ClOrdID}\x0155={Symbol}\x01",
	}
}

func TestValidateSuccess(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = validTemplate()
	fs.rules[ruleID] = store.RuleRecord{
		ID: ruleID, TemplateID: tmplID, Field: "ClOrdID", Type: "seq",
		Params: map[string]any{"prefix": "X", "start": float64(1), "step": float64(1)},
	}
	fs.rules[ruleID2] = store.RuleRecord{
		ID: ruleID2, TemplateID: tmplID, Field: "Symbol", Type: "choice",
		Params: map[string]any{"values": []any{"AAPL", "MSFT"}},
	}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates/"+tmplID+"/validate", "")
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

func TestValidateLookupHit(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{
		ID: tmplID, Name: "lookup", Protocol: "fix", Body: "35=D\x0155={Symbol}\x01",
	}
	fs.rules[ruleID] = store.RuleRecord{
		ID: ruleID, TemplateID: tmplID, Field: "Symbol", Type: "lookup",
		Params: map[string]any{"instrument": "AAPL", "field": "ticker"},
	}
	fs.catalogs = map[string]map[string]any{"AAPL": {"ticker": "AAPL"}}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates/"+tmplID+"/validate", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	body := decode[struct {
		Valid  bool   `json:"valid"`
		Sample string `json:"sample"`
	}](t, rec)
	if !body.Valid {
		t.Fatal("valid = false")
	}
	if !strings.Contains(body.Sample, "AAPL") {
		t.Fatalf("sample %q missing catalog value", body.Sample)
	}
}

func TestValidateLookupMiss(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{
		ID: tmplID, Name: "lookup", Protocol: "fix", Body: "35=D\x0155={Symbol}\x01",
	}
	fs.rules[ruleID] = store.RuleRecord{
		ID: ruleID, TemplateID: tmplID, Field: "Symbol", Type: "lookup",
		Params: map[string]any{"instrument": "MSFT", "field": "ticker"},
	}
	fs.catalogs = map[string]map[string]any{"AAPL": {"ticker": "AAPL"}}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates/"+tmplID+"/validate", "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestValidateUnmatchedPlaceholder(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{
		ID: tmplID, Name: "bad", Protocol: "fix", Body: "35=D\x0111={Missing}\x01",
	}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates/"+tmplID+"/validate", "")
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

func TestValidateRefFallback(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{
		ID: tmplID, Name: "cancel", Protocol: "fix", Body: "35=F\x0141={OrigClOrdID}\x01",
	}
	fs.rules[ruleID] = store.RuleRecord{
		ID: ruleID, TemplateID: tmplID, Field: "OrigClOrdID", Type: "ref",
		Params: map[string]any{
			"ref_field":       "ClOrdID",
			"fallback_prefix": "ORD",
			"fallback_start":  float64(1),
			"fallback_step":   float64(1),
		},
	}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates/"+tmplID+"/validate", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	body := decode[struct {
		Valid  bool   `json:"valid"`
		Sample string `json:"sample"`
	}](t, rec)
	if !body.Valid || body.Sample == "" {
		t.Fatalf("body = %+v, want valid sample", body)
	}
	if !strings.Contains(body.Sample, "\x0141=ORD1\x01") {
		t.Fatalf("sample %q missing fallback tag 41=ORD1", body.Sample)
	}
}

func TestValidateBadProtocol(t *testing.T) {
	fs := newFakeStore()
	fs.templates[tmplID] = store.TemplateRecord{
		ID: tmplID, Name: "bad", Protocol: "xml", Body: "35=D",
	}
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/templates/"+tmplID+"/validate", "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestValidateNotFound(t *testing.T) {
	h := NewRouter(newFakeStore())
	rec := do(t, h, http.MethodPost, "/api/v1/templates/"+missingID+"/validate", "")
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
