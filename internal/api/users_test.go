package api

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/loadtest/internal/store"
)

const workerUserID = "77777777-7777-4777-8777-777777777777"

type userViewBody struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Endpoint     string `json:"endpoint"`
	Protocol     string `json:"protocol"`
	SenderCompID string `json:"sender_comp_id"`
	TargetCompID string `json:"target_comp_id"`
	Enabled      bool   `json:"enabled"`
	Status       string `json:"status"`
	InUseBy      string `json:"in_use_by"`
	HasPassword  bool   `json:"has_password"`
}

type claimedUserBody struct {
	userViewBody
	Password string `json:"password"`
}

func TestWorkerUserCRUD(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	rec := do(t, h, http.MethodPost, "/api/v1/worker-users",
		`{"name":"u1","endpoint":"h:1","protocol":"lme","password":"pw",`+
			`"sender_comp_id":"S","target_comp_id":"T"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), `"password":`) {
		t.Fatalf("create response leaked password: %s", rec.Body)
	}
	created := decode[userViewBody](t, rec)
	if !isUUIDv4Shape(created.ID) {
		t.Fatalf("id %q is not a UUIDv4", created.ID)
	}
	if created.Protocol != "bin" {
		t.Fatalf("protocol = %q, want bin", created.Protocol)
	}
	if created.Status != "AVAILABLE" || !created.Enabled || !created.HasPassword {
		t.Fatalf("created = %+v", created)
	}
	if created.SenderCompID != "S" || created.TargetCompID != "T" {
		t.Fatalf("comp ids = %+v", created)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/worker-users", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body %s", rec.Code, rec.Body)
	}
	list := decode[[]userViewBody](t, rec)
	if len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("list = %+v", list)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/worker-users/"+created.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, body %s", rec.Code, rec.Body)
	}
	if got := decode[userViewBody](t, rec); got.Name != "u1" {
		t.Fatalf("get name = %q", got.Name)
	}

	// Blank password on update must preserve the stored credential.
	rec = do(t, h, http.MethodPut, "/api/v1/worker-users/"+created.ID,
		`{"name":"u2","endpoint":"h:2","protocol":"fix","enabled":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body %s", rec.Code, rec.Body)
	}
	updated := decode[userViewBody](t, rec)
	if updated.Name != "u2" || updated.Protocol != "fix" || updated.Enabled {
		t.Fatalf("updated = %+v", updated)
	}
	if fs.users[created.ID].Password != "pw" {
		t.Fatalf("blank password update changed password to %q", fs.users[created.ID].Password)
	}

	rec = do(t, h, http.MethodDelete, "/api/v1/worker-users/"+created.ID, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body %s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodGet, "/api/v1/worker-users/"+created.ID, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, body %s", rec.Code, rec.Body)
	}
}

func TestWorkerUserValidation(t *testing.T) {
	h := NewRouter(newFakeStore())
	for _, body := range []string{
		`{"endpoint":"h:1","protocol":"fix","password":"p"}`,
		`{"name":"n","protocol":"fix","password":"p"}`,
		`{"name":"n","endpoint":"h:1","password":"p"}`,
		`{"name":"n","endpoint":"h:1","protocol":"fix"}`,
		`{"name":"n","endpoint":"h:1","protocol":"xml","password":"p"}`,
	} {
		rec := do(t, h, http.MethodPost, "/api/v1/worker-users", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s status = %d, body %s", body, rec.Code, rec.Body)
		}
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/worker-users/not-a-uuid", ""},
		{http.MethodPut, "/api/v1/worker-users/not-a-uuid", `{"name":"n","endpoint":"h:1","protocol":"fix"}`},
		{http.MethodDelete, "/api/v1/worker-users/not-a-uuid", ""},
	} {
		rec := do(t, h, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s %s status = %d, want 400, body %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/worker-users/" + workerUserID, ""},
		{http.MethodPut, "/api/v1/worker-users/" + workerUserID, `{"name":"n","endpoint":"h:1","protocol":"fix"}`},
		{http.MethodDelete, "/api/v1/worker-users/" + workerUserID, ""},
		{http.MethodPost, "/api/v1/worker-users/" + workerUserID + "/release", `{"worker_id":"w"}`},
		{http.MethodPost, "/api/v1/worker-users/" + workerUserID + "/test", ""},
	} {
		rec := do(t, h, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s status = %d, want 404, body %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

func createTestUser(t *testing.T, h http.Handler, body string) userViewBody {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/api/v1/worker-users", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user status = %d, body %s", rec.Code, rec.Body)
	}
	return decode[userViewBody](t, rec)
}

func TestWorkerUserClaimAndRelease(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	u1 := createTestUser(t, h, `{"name":"a","endpoint":"h:1","protocol":"fix","password":"pw1"}`)
	u2 := createTestUser(t, h, `{"name":"b","endpoint":"h:2","protocol":"fix","password":"pw2"}`)
	_ = createTestUser(t, h, `{"name":"c","endpoint":"h:3","protocol":"bin","password":"pw3"}`)

	rec := do(t, h, http.MethodPost, "/api/v1/worker-users/claim", `{"protocol":"fix","worker_id":"w1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("claim 1 status = %d, body %s", rec.Code, rec.Body)
	}
	c1 := decode[claimedUserBody](t, rec)
	if c1.Password == "" || c1.Status != "IN_USE" || c1.InUseBy != "w1" {
		t.Fatalf("claim 1 = %+v", c1)
	}

	rec = do(t, h, http.MethodPost, "/api/v1/worker-users/claim", `{"protocol":"fix","worker_id":"w2"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("claim 2 status = %d, body %s", rec.Code, rec.Body)
	}
	c2 := decode[claimedUserBody](t, rec)
	if c2.ID == c1.ID {
		t.Fatalf("claim 2 returned same user %q", c2.ID)
	}
	if c2.ID != u1.ID && c2.ID != u2.ID {
		t.Fatalf("claim 2 = %+v", c2)
	}

	rec = do(t, h, http.MethodPost, "/api/v1/worker-users/claim", `{"protocol":"fix","worker_id":"w3"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("claim 3 status = %d, want 204, body %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodPost, "/api/v1/worker-users/claim", `{"protocol":"bin","worker_id":"wb"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("claim bin status = %d, body %s", rec.Code, rec.Body)
	}
	if cb := decode[claimedUserBody](t, rec); cb.Protocol != "bin" {
		t.Fatalf("bin claim = %+v", cb)
	}

	rec = do(t, h, http.MethodPost, "/api/v1/worker-users/"+c1.ID+"/release", `{"worker_id":"w1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("release status = %d, body %s", rec.Code, rec.Body)
	}
	rec = do(t, h, http.MethodPost, "/api/v1/worker-users/claim", `{"protocol":"fix","worker_id":"w3"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("re-claim status = %d, body %s", rec.Code, rec.Body)
	}
	if again := decode[claimedUserBody](t, rec); again.ID != c1.ID {
		t.Fatalf("re-claim = %+v, want %q", again, c1.ID)
	}

	if rec := do(t, h, http.MethodPost, "/api/v1/worker-users/"+c2.ID+"/release", `{"worker_id":"intruder"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("release by wrong worker status = %d, body %s", rec.Code, rec.Body)
	}

	for _, body := range []string{
		`{"protocol":"xml","worker_id":"w"}`,
		`{"protocol":"fix"}`,
	} {
		if rec := do(t, h, http.MethodPost, "/api/v1/worker-users/claim", body); rec.Code != http.StatusBadRequest {
			t.Fatalf("claim body %s status = %d, body %s", body, rec.Code, rec.Body)
		}
	}
}

func TestWorkerUserClaimScopedToRun(t *testing.T) {
	fs := newFakeStore()
	h := NewRouter(fs)

	u1 := createTestUser(t, h, `{"name":"a","endpoint":"h:1","protocol":"fix","password":"pw1"}`)
	u2 := createTestUser(t, h, `{"name":"b","endpoint":"h:2","protocol":"fix","password":"pw2"}`)
	fs.runUsers[runID] = []string{u1.ID}

	rec := do(t, h, http.MethodPost, "/api/v1/worker-users/claim",
		`{"protocol":"fix","worker_id":"w1","run_id":"`+runID+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("scoped claim status = %d, body %s", rec.Code, rec.Body)
	}
	if got := decode[claimedUserBody](t, rec); got.ID != u1.ID {
		t.Fatalf("scoped claim = %+v, want %q", got, u1.ID)
	}

	rec = do(t, h, http.MethodPost, "/api/v1/worker-users/claim",
		`{"protocol":"fix","worker_id":"w2","run_id":"`+runID+`"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("scoped claim outside pool status = %d, want 204, body %s", rec.Code, rec.Body)
	}

	// An empty run_id falls back to any available user.
	rec = do(t, h, http.MethodPost, "/api/v1/worker-users/claim",
		`{"protocol":"fix","worker_id":"w3"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("fallback claim status = %d, body %s", rec.Code, rec.Body)
	}
	if got := decode[claimedUserBody](t, rec); got.ID != u2.ID {
		t.Fatalf("fallback claim = %+v, want %q", got, u2.ID)
	}
}

func TestWorkerUserTestEndpoint(t *testing.T) {
	addr := startFIXMock(t)
	fs := newFakeStore()
	h := NewRouter(fs)
	fs.users[workerUserID] = store.WorkerUser{
		ID: workerUserID, Name: "fixuser", Endpoint: addr, Protocol: "fix",
		Password: "pw", SenderCompID: "SENDER", TargetCompID: "TARGET",
		Enabled: true, Status: "AVAILABLE",
	}

	rec := do(t, h, http.MethodPost, "/api/v1/worker-users/"+workerUserID+"/test", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("test status = %d, body %s", rec.Code, rec.Body)
	}
	body := decode[struct {
		OK    bool `json:"ok"`
		Steps []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
			Detail string `json:"detail"`
		} `json:"steps"`
	}](t, rec)
	if !body.OK {
		t.Fatalf("ok = false, steps %+v", body.Steps)
	}
	if len(body.Steps) != 3 {
		t.Fatalf("got %d steps, want 3", len(body.Steps))
	}
	for _, s := range body.Steps {
		if s.Status != "ok" {
			t.Fatalf("step %s = %q, want ok", s.Name, s.Status)
		}
	}
}

// startFIXMock runs a tiny FIX 4.2 server that answers a logon with a logon
// ack and a logout with a logout ack.
func startFIXMock(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleFIXMock(conn)
		}
	}()
	return ln.Addr().String()
}

func handleFIXMock(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	msg, err := readMockFIX(r)
	if err != nil {
		return // connectivity probe connects and closes
	}
	if !strings.Contains(msg, "35=A"+soh) {
		return
	}
	_, _ = conn.Write([]byte(mockFIX("A", "1")))
	msg, err = readMockFIX(r)
	if err != nil || !strings.Contains(msg, "35=5"+soh) {
		return
	}
	_, _ = conn.Write([]byte(mockFIX("5", "2")))
}

const soh = "\x01"

func readMockFIX(r *bufio.Reader) (string, error) {
	var b strings.Builder
	for {
		field, err := r.ReadString(soh[0])
		if err != nil {
			return b.String(), err
		}
		b.WriteString(field)
		if strings.HasPrefix(field, "10=") {
			return b.String(), nil
		}
	}
}

func mockFIX(msgType, seq string) string {
	body := "35=" + msgType + soh + "34=" + seq + soh
	body += "49=EXCH" + soh + "56=CLIENT" + soh
	body += "52=" + time.Now().UTC().Format("20060102-15:04:05.000") + soh
	head := "8=FIX.4.2" + soh + "9=" + strconv.Itoa(len(body)) + soh
	sum := 0
	for _, c := range []byte(head + body) {
		sum += int(c)
	}
	return head + body + "10=" + fmt.Sprintf("%03d", sum%256) + soh
}
