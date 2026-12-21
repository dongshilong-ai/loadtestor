package sessiontest

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- mock FIX server -------------------------------------------------------

type mockServer struct {
	ln   net.Listener
	stop chan struct{}
	once sync.Once

	mu   sync.Mutex
	errs []error
}

func startMock(t *testing.T, reply bool) *mockServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ms := &mockServer{ln: ln, stop: make(chan struct{})}
	go ms.serve(reply)
	t.Cleanup(ms.Close)
	return ms
}

func (m *mockServer) addr() string { return m.ln.Addr().String() }

func (m *mockServer) Close() {
	m.once.Do(func() {
		close(m.stop)
		_ = m.ln.Close()
	})
}

func (m *mockServer) addErr(err error) {
	m.mu.Lock()
	m.errs = append(m.errs, err)
	m.mu.Unlock()
}

func (m *mockServer) errors() []error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]error(nil), m.errs...)
}

func (m *mockServer) serve(reply bool) {
	for {
		conn, err := m.ln.Accept()
		if err != nil {
			return
		}
		go m.handle(conn, reply)
	}
}

func (m *mockServer) handle(conn net.Conn, reply bool) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	raw, err := readFIXMessage(r)
	if err != nil {
		// Connectivity probes connect and close without sending data.
		return
	}
	fields, err := validateFIX(raw)
	if err != nil {
		m.addErr(fmt.Errorf("logon encoding: %w", err))
		return
	}
	if fields[35] != "A" {
		m.addErr(fmt.Errorf("expected logon, got msg type %q", fields[35]))
		return
	}
	if fields[553] == "" || fields[554] == "" {
		m.addErr(fmt.Errorf("logon missing 553/554: %v", fields))
		return
	}
	if !reply {
		<-m.stop
		return
	}
	if err := writeFIX(conn, "A", map[int]string{34: "1"}); err != nil {
		m.addErr(fmt.Errorf("write logon ack: %w", err))
		return
	}
	raw, err = readFIXMessage(r)
	if err != nil {
		m.addErr(fmt.Errorf("read logout: %w", err))
		return
	}
	fields, err = validateFIX(raw)
	if err != nil {
		m.addErr(fmt.Errorf("logout encoding: %w", err))
		return
	}
	if fields[35] != "5" {
		m.addErr(fmt.Errorf("expected logout, got msg type %q", fields[35]))
		return
	}
	if err := writeFIX(conn, "5", map[int]string{34: "2"}); err != nil {
		m.addErr(fmt.Errorf("write logout ack: %w", err))
	}
}

func readFIXMessage(r *bufio.Reader) (string, error) {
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

// validateFIX checks the body length (9) and checksum (10) of a raw FIX
// message and returns its parsed fields.
func validateFIX(raw string) (map[int]string, error) {
	parts := strings.Split(raw, soh)
	if len(parts) < 3 || parts[0] != "8=FIX.4.2" {
		return nil, fmt.Errorf("bad begin string in %q", raw)
	}
	fields := map[int]string{}
	for _, p := range parts {
		if p == "" {
			continue
		}
		tag, val, ok := strings.Cut(p, "=")
		if !ok {
			return nil, fmt.Errorf("bad field %q", p)
		}
		n, err := strconv.Atoi(tag)
		if err != nil {
			return nil, fmt.Errorf("bad tag %q", tag)
		}
		fields[n] = val
	}

	i9 := strings.Index(raw, soh+"9=")
	if i9 < 0 {
		return nil, fmt.Errorf("missing 9")
	}
	afterTag9 := i9 + len(soh+"9=")
	sohAfter9 := strings.Index(raw[afterTag9:], soh)
	if sohAfter9 < 0 {
		return nil, fmt.Errorf("unterminated 9 field")
	}
	bodyStart := afterTag9 + sohAfter9 + 1

	i10 := strings.Index(raw, soh+"10=")
	if i10 < 0 {
		return nil, fmt.Errorf("missing 10")
	}
	i10++
	body := raw[bodyStart:i10]
	wantLen, err := strconv.Atoi(fields[9])
	if err != nil {
		return nil, fmt.Errorf("bad 9 value %q", fields[9])
	}
	if len(body) != wantLen {
		return nil, fmt.Errorf("body length = %d, want %d", len(body), wantLen)
	}

	var sum int
	for i := 0; i < i10; i++ {
		sum += int(raw[i])
	}
	wantSum := fmt.Sprintf("%03d", sum%256)
	if fields[10] != wantSum {
		return nil, fmt.Errorf("checksum = %q, want %q", fields[10], wantSum)
	}
	return fields, nil
}

func writeFIX(w interface{ Write([]byte) (int, error) }, msgType string, extra map[int]string) error {
	body := "35=" + msgType + soh
	body += "34=" + extra[34] + soh
	body += "49=EXCH" + soh + "56=CLIENT" + soh
	body += "52=" + time.Now().UTC().Format("20060102-15:04:05.000") + soh
	if msgType == "5" {
		body += "58=bye" + soh
	}
	head := "8=FIX.4.2" + soh + "9=" + strconv.Itoa(len(body)) + soh
	sum := 0
	for i := 0; i < len(head)+len(body); i++ {
		if i < len(head) {
			sum += int(head[i])
		} else {
			sum += int(body[i-len(head)])
		}
	}
	msg := head + body + "10=" + fmt.Sprintf("%03d", sum%256) + soh
	_, err := w.Write([]byte(msg))
	return err
}

// --- tests -----------------------------------------------------------------

func TestConnectivityOK(t *testing.T) {
	ms := startMock(t, true)
	steps := Test(context.Background(), Target{Endpoint: ms.addr(), Protocol: "bin"}, time.Second)
	if len(steps) != 3 {
		t.Fatalf("got %d steps, want 3: %+v", len(steps), steps)
	}
	if steps[0].Name != "Connectivity" || steps[0].Status != "ok" {
		t.Fatalf("connectivity = %+v", steps[0])
	}
}

func TestConnectivityFail(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	steps := Test(context.Background(), Target{Endpoint: addr, Protocol: "bin"}, 300*time.Millisecond)
	if steps[0].Status != "fail" {
		t.Fatalf("connectivity = %+v, want fail", steps[0])
	}
}

func TestBINLoginAndLogoffSkipped(t *testing.T) {
	ms := startMock(t, true)
	steps := Test(context.Background(), Target{
		Name: "binuser", Endpoint: ms.addr(), Protocol: "bin", Password: "pw",
	}, time.Second)
	if steps[0].Status != "ok" {
		t.Fatalf("connectivity = %+v", steps[0])
	}
	if steps[1].Status != "skipped" || steps[2].Status != "skipped" {
		t.Fatalf("login/logoff = %+v / %+v, want skipped", steps[1], steps[2])
	}
	if steps[1].Detail != "binary session client not configured" {
		t.Fatalf("login detail = %q", steps[1].Detail)
	}
}

func TestFIXLoginAndLogoffOK(t *testing.T) {
	ms := startMock(t, true)
	steps := Test(context.Background(), Target{
		Name: "fixuser", Endpoint: ms.addr(), Protocol: "fix", Password: "secret",
		SenderCompID: "SENDER", TargetCompID: "TARGET",
	}, time.Second)
	for _, s := range steps {
		if s.Status != "ok" {
			t.Fatalf("step %s = %+v, want ok", s.Name, s)
		}
	}
	if errs := ms.errors(); len(errs) > 0 {
		t.Fatalf("mock server errors: %v", errs)
	}
}

func TestFIXLoginFailsWithoutReply(t *testing.T) {
	ms := startMock(t, false)
	steps := Test(context.Background(), Target{
		Name: "fixuser", Endpoint: ms.addr(), Protocol: "fix", Password: "secret",
		SenderCompID: "SENDER", TargetCompID: "TARGET",
	}, 300*time.Millisecond)
	if steps[1].Status != "fail" {
		t.Fatalf("login = %+v, want fail", steps[1])
	}
	if steps[2].Status != "skipped" {
		t.Fatalf("logoff = %+v, want skipped", steps[2])
	}
}

func TestFIXMissingCompIDsSkipped(t *testing.T) {
	ms := startMock(t, true)
	steps := Test(context.Background(), Target{
		Name: "fixuser", Endpoint: ms.addr(), Protocol: "fix", Password: "secret",
	}, time.Second)
	if steps[1].Status != "skipped" || steps[2].Status != "skipped" {
		t.Fatalf("login/logoff = %+v / %+v, want skipped", steps[1], steps[2])
	}
	if !strings.Contains(steps[1].Detail, "comp IDs") {
		t.Fatalf("login detail = %q", steps[1].Detail)
	}
}
