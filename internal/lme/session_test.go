package lme

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestKey(t *testing.T) (*rsa.PrivateKey, []byte) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}
	return key, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

type mockGateway struct {
	t             *testing.T
	ln            net.Listener
	logonStatus   uint8
	testRequestID string
	frames        chan []byte
	mu            sync.Mutex
	conns         []net.Conn
}

func newMockGateway(t *testing.T) *mockGateway {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	g := &mockGateway{t: t, ln: ln, frames: make(chan []byte, 256)}
	go g.accept()
	return g
}

func (g *mockGateway) Addr() string { return g.ln.Addr().String() }

func (g *mockGateway) Close() {
	_ = g.ln.Close()
	g.mu.Lock()
	for _, c := range g.conns {
		_ = c.Close()
	}
	g.mu.Unlock()
}

func (g *mockGateway) closeConns() {
	g.mu.Lock()
	for _, c := range g.conns {
		_ = c.Close()
	}
	g.conns = nil
	g.mu.Unlock()
}

func (g *mockGateway) accept() {
	for {
		conn, err := g.ln.Accept()
		if err != nil {
			return
		}
		g.mu.Lock()
		g.conns = append(g.conns, conn)
		g.mu.Unlock()
		go g.handle(conn)
	}
}

func (g *mockGateway) handle(conn net.Conn) {
	defer conn.Close()
	logon, err := readFrame(conn)
	if err != nil {
		return
	}
	g.frames <- logon
	if g.logonStatus != 0 {
		out, _ := Encode(Header{MsgType: MsgLogout, SeqNum: 1, CompID: "GW", SendingTime: time.Now()}, map[string]any{"SessionStatus": g.logonStatus})
		_, _ = conn.Write(out)
		return
	}
	out, _ := Encode(Header{MsgType: MsgLogon, SeqNum: 1, CompID: "GW", SendingTime: time.Now()}, map[string]any{
		"NextExpectedMsgSeqNum": uint32(2),
		"HeartbeatInterval":     uint32(30),
		"SessionStatus":         uint8(0),
	})
	if _, err := conn.Write(out); err != nil {
		return
	}
	if g.testRequestID != "" {
		tr, _ := Encode(Header{MsgType: MsgTestRequest, SeqNum: 2, CompID: "GW", SendingTime: time.Now()}, map[string]any{"TestRequestID": g.testRequestID})
		_, _ = conn.Write(tr)
	}
	for {
		frame, err := readFrame(conn)
		if err != nil {
			return
		}
		g.frames <- frame
		h, _ := DecodeHeader(frame)
		if h.MsgType == MsgLogout {
			out, _ := Encode(Header{MsgType: MsgLogout, SeqNum: 3, CompID: "GW", SendingTime: time.Now()}, map[string]any{"SessionStatus": uint8(4)})
			_, _ = conn.Write(out)
			return
		}
	}
}

func (g *mockGateway) nextFrame(t *testing.T) []byte {
	t.Helper()
	select {
	case f := <-g.frames:
		return f
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for gateway frame")
		return nil
	}
}

func TestSessionDialAndSend(t *testing.T) {
	key, pub := newTestKey(t)
	gw := newMockGateway(t)
	defer gw.Close()

	s, err := Dial(context.Background(), Config{
		Endpoint:          gw.Addr(),
		CompID:            "LT",
		Password:          "pw",
		PublicKeyPEM:      pub,
		HeartbeatInterval: time.Hour,
		LogonTimeout:      2 * time.Second,
	})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}

	logon := gw.nextFrame(t)
	h, err := DecodeHeader(logon)
	if err != nil {
		t.Fatalf("DecodeHeader(logon): %v", err)
	}
	if h.MsgType != MsgLogon || h.SeqNum != 1 || h.CompID != "LT" {
		t.Fatalf("logon header = %+v", h)
	}
	off, ok := fieldOffset(logon, schemas[MsgLogon], "Password")
	if !ok {
		t.Fatalf("logon has no password field")
	}
	encoded := strings.TrimRight(string(logon[off:off+450]), "\x00")
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode password base64: %v", err)
	}
	plain, err := rsa.DecryptOAEP(sha1.New(), rand.Reader, key, raw, nil)
	if err != nil {
		t.Fatalf("decrypt password: %v", err)
	}
	if !strings.HasSuffix(string(plain), "pw") {
		t.Fatalf("decrypted password = %q, want suffix pw", plain)
	}

	if err := s.Send(`{"MsgType":"TestRequest","TestRequestID":"T1"}`); err != nil {
		t.Fatalf("Send: %v", err)
	}
	frame := gw.nextFrame(t)
	h, _ = DecodeHeader(frame)
	if h.MsgType != MsgTestRequest || h.SeqNum != 2 {
		t.Fatalf("sent header = %+v, want test request seq 2", h)
	}
	if got := fieldString(frame, schemas[MsgTestRequest], "TestRequestID"); got != "T1" {
		t.Fatalf("TestRequestID = %q, want T1", got)
	}

	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	frame = gw.nextFrame(t)
	h, _ = DecodeHeader(frame)
	if h.MsgType != MsgLogout || h.SeqNum != 3 {
		t.Fatalf("logout header = %+v, want logout seq 3", h)
	}
}

func TestSessionLogonRejected(t *testing.T) {
	_, pub := newTestKey(t)
	gw := newMockGateway(t)
	defer gw.Close()
	gw.logonStatus = 5

	_, err := Dial(context.Background(), Config{
		Endpoint:     gw.Addr(),
		CompID:       "LT",
		Password:     "pw",
		PublicKeyPEM: pub,
		LogonTimeout: 2 * time.Second,
	})
	if err == nil || !strings.Contains(err.Error(), "status 5") {
		t.Fatalf("Dial error = %v, want session status 5", err)
	}
}

func TestSessionRespondsToTestRequest(t *testing.T) {
	_, pub := newTestKey(t)
	gw := newMockGateway(t)
	defer gw.Close()
	gw.testRequestID = "PING"

	s, err := Dial(context.Background(), Config{
		Endpoint:          gw.Addr(),
		CompID:            "LT",
		Password:          "pw",
		PublicKeyPEM:      pub,
		HeartbeatInterval: time.Hour,
		LogonTimeout:      2 * time.Second,
	})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer s.Close()

	_ = gw.nextFrame(t) // logon
	frame := gw.nextFrame(t)
	h, _ := DecodeHeader(frame)
	if h.MsgType != MsgHeartbeat {
		t.Fatalf("msg type = %d, want heartbeat", h.MsgType)
	}
	if got := fieldString(frame, schemas[MsgHeartbeat], "ReferenceTestRequestID"); got != "PING" {
		t.Fatalf("ReferenceTestRequestID = %q, want PING", got)
	}
}

func TestSessionReconnect(t *testing.T) {
	_, pub := newTestKey(t)
	gw := newMockGateway(t)
	defer gw.Close()

	s, err := Dial(context.Background(), Config{
		Endpoint:          gw.Addr(),
		CompID:            "LT",
		Password:          "pw",
		PublicKeyPEM:      pub,
		HeartbeatInterval: time.Hour,
		LogonTimeout:      2 * time.Second,
	})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer s.Close()
	_ = gw.nextFrame(t) // first logon

	gw.closeConns()
	deadline := time.Now().Add(3 * time.Second)
	for {
		s.mu.Lock()
		readErr := s.readErr
		s.mu.Unlock()
		if readErr != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("session did not notice the disconnect")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.Send(`{"MsgType":"TestRequest","TestRequestID":"X"}`); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("Send after disconnect = %v, want ErrDisconnected", err)
	}

	if err := s.Reconnect(context.Background()); err != nil {
		t.Fatalf("Reconnect: %v", err)
	}
	logon := gw.nextFrame(t)
	h, _ := DecodeHeader(logon)
	if h.MsgType != MsgLogon || h.SeqNum != 1 {
		t.Fatalf("reconnect logon header = %+v, want logon seq 1", h)
	}
	if err := s.Send(`{"MsgType":"TestRequest","TestRequestID":"T2"}`); err != nil {
		t.Fatalf("Send after reconnect: %v", err)
	}
	frame := gw.nextFrame(t)
	h, _ = DecodeHeader(frame)
	if h.MsgType != MsgTestRequest || h.SeqNum != 2 {
		t.Fatalf("sent header after reconnect = %+v, want test request seq 2", h)
	}
}
