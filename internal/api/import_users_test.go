package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/loadtest/internal/store"
)

type importErrorBody struct {
	Row   int    `json:"row"`
	Error string `json:"error"`
}

type importResultBody struct {
	Imported int               `json:"imported"`
	Failed   int               `json:"failed"`
	Errors   []importErrorBody `json:"errors"`
}

func postCSV(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/worker-users/import", strings.NewReader(body))
	req.Header.Set("Content-Type", "text/csv")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func usersByName(fs *fakeStore) map[string]store.WorkerUser {
	out := make(map[string]store.WorkerUser, len(fs.users))
	for _, u := range fs.users {
		out[u.Name] = u
	}
	return out
}

func TestImportUsersWithHeader(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	body := "endpoint,name,protocol,password,enabled,sender_comp_id,target_comp_id,notes\n" +
		"h1:1,alpha,lme,pw1,yes,S1,T1,ignored\n" +
		"h2:2,beta,FIX,pw2,0,,,\n"
	rec := postCSV(t, h, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	res := decode[importResultBody](t, rec)
	if res.Imported != 2 || res.Failed != 0 || len(res.Errors) != 0 {
		t.Fatalf("result = %+v", res)
	}

	got := usersByName(fs)
	alpha, ok := got["alpha"]
	if !ok {
		t.Fatalf("alpha not imported: %+v", got)
	}
	if !isUUIDv4Shape(alpha.ID) {
		t.Fatalf("alpha id %q is not a UUIDv4", alpha.ID)
	}
	if alpha.Endpoint != "h1:1" || alpha.Protocol != "bin" || !alpha.Enabled ||
		alpha.Password != "pw1" || alpha.SenderCompID != "S1" || alpha.TargetCompID != "T1" ||
		alpha.Status != "AVAILABLE" {
		t.Fatalf("alpha = %+v", alpha)
	}
	beta, ok := got["beta"]
	if !ok {
		t.Fatalf("beta not imported: %+v", got)
	}
	if beta.Endpoint != "h2:2" || beta.Protocol != "fix" || beta.Enabled ||
		beta.SenderCompID != "" || beta.TargetCompID != "" {
		t.Fatalf("beta = %+v", beta)
	}
}

func TestImportUsersNoHeaderFixedOrder(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	body := "gamma,g:3,bin,pw3,S,T,true\n" +
		"delta,g:4,fix,pw4,,,false\n"
	rec := postCSV(t, h, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	res := decode[importResultBody](t, rec)
	if res.Imported != 2 || res.Failed != 0 || len(res.Errors) != 0 {
		t.Fatalf("result = %+v", res)
	}
	got := usersByName(fs)
	if len(got) != 2 {
		t.Fatalf("imported users = %+v", got)
	}
	if got["gamma"].Protocol != "bin" || !got["gamma"].Enabled {
		t.Fatalf("gamma = %+v", got["gamma"])
	}
	if got["delta"].Protocol != "fix" || got["delta"].Enabled {
		t.Fatalf("delta = %+v", got["delta"])
	}
}

func TestImportUsersMixedValidInvalid(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	body := "name,endpoint,protocol,password\n" +
		"ok1,h:1,fix,pw\n" +
		"ok2,h:2,lme,pw\n" +
		"badport,h:0,fix,pw\n" +
		"badproto,h:3,udp,pw\n" +
		"nopw,h:4,fix,\n"
	rec := postCSV(t, h, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	res := decode[importResultBody](t, rec)
	if res.Imported != 2 || res.Failed != 3 {
		t.Fatalf("result = %+v", res)
	}
	wantRows := []int{4, 5, 6}
	if len(res.Errors) != len(wantRows) {
		t.Fatalf("errors = %+v", res.Errors)
	}
	for i, want := range wantRows {
		if res.Errors[i].Row != want {
			t.Fatalf("error %d row = %d, want %d (%+v)", i, res.Errors[i].Row, want, res.Errors)
		}
		if res.Errors[i].Error == "" {
			t.Fatalf("error %d has empty message", i)
		}
	}
	if len(fs.users) != 2 {
		t.Fatalf("imported %d users, want 2", len(fs.users))
	}
}

func TestImportUsersRowErrors(t *testing.T) {
	cases := []struct{ name, row, wantErr string }{
		{"empty name", ",h:1,fix,pw", "name is required"},
		{"endpoint missing port", "x,host,fix,pw", "endpoint must be host:port"},
		{"endpoint port out of range", "x,h:70000,fix,pw", "endpoint must be host:port"},
		{"endpoint missing host", "x,:1234,fix,pw", "endpoint must be host:port"},
		{"empty password", "x,h:1,fix,", "password is required"},
		{"bad protocol", "x,h:1,udp,pw", "protocol must be fix or bin"},
		{"empty protocol", "x,h:1,,pw", "protocol must be fix or bin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fs := newFakeStore()
			h := NewRouter(fs)
			body := "name,endpoint,protocol,password\n" + tc.row + "\n"
			rec := postCSV(t, h, body)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
			}
			res := decode[importResultBody](t, rec)
			if res.Imported != 0 || res.Failed != 1 || len(res.Errors) != 1 {
				t.Fatalf("result = %+v", res)
			}
			if res.Errors[0].Row != 2 {
				t.Fatalf("row = %d, want 2", res.Errors[0].Row)
			}
			if res.Errors[0].Error != tc.wantErr {
				t.Fatalf("error = %q, want %q", res.Errors[0].Error, tc.wantErr)
			}
			if len(fs.users) != 0 {
				t.Fatalf("imported %d users, want 0", len(fs.users))
			}
		})
	}
}

func TestImportUsersMalformedCSV(t *testing.T) {
	h := NewRouter(newFakeStore())
	body := "name,endpoint,protocol,password\n\"unterminated,h:1,fix,pw\n"
	rec := postCSV(t, h, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body %s", rec.Code, rec.Body)
	}
}

func TestImportUsersTooManyRows(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	var b strings.Builder
	b.WriteString("name,endpoint,protocol,password\n")
	for i := 0; i < 5001; i++ {
		fmt.Fprintf(&b, "u%d,h:1,fix,pw\n", i)
	}
	rec := postCSV(t, h, b.String())
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body %s", rec.Code, rec.Body)
	}
	if len(fs.users) != 0 {
		t.Fatalf("imported %d users, want 0", len(fs.users))
	}
}

func TestImportUsersClaimableAfterImport(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	rec := postCSV(t, h, "name,endpoint,protocol,password\nclaimer,h:1,lme,pw\n")
	if rec.Code != http.StatusOK {
		t.Fatalf("import status = %d, body %s", rec.Code, rec.Body)
	}
	if res := decode[importResultBody](t, rec); res.Imported != 1 {
		t.Fatalf("result = %+v", res)
	}

	rec = do(t, h, http.MethodPost, "/api/v1/worker-users/claim", `{"protocol":"bin","worker_id":"w1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("claim status = %d, body %s", rec.Code, rec.Body)
	}
	claimed := decode[claimedUserBody](t, rec)
	if claimed.Name != "claimer" || claimed.Status != "IN_USE" || claimed.Password != "pw" {
		t.Fatalf("claimed = %+v", claimed)
	}
}
