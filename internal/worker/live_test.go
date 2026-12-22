package worker

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.com/loadtest/internal/lme"
)

func newWorkerTestKey(t *testing.T) (*rsa.PrivateKey, []byte) {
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

func readLMEFrame(r io.Reader) ([]byte, error) {
	var head [3]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	if head[0] != 0x02 {
		return nil, fmt.Errorf("bad STX %#x", head[0])
	}
	n := int(binary.LittleEndian.Uint16(head[1:3]))
	frame := make([]byte, n)
	copy(frame, head[:])
	if _, err := io.ReadFull(r, frame[3:]); err != nil {
		return nil, err
	}
	return frame, nil
}

type lmeMockGateway struct {
	t      *testing.T
	ln     net.Listener
	frames chan []byte
}

func newLMEMockGateway(t *testing.T) *lmeMockGateway {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	g := &lmeMockGateway{t: t, ln: ln, frames: make(chan []byte, 64)}
	go g.serve()
	return g
}

func (g *lmeMockGateway) Addr() string { return g.ln.Addr().String() }

func (g *lmeMockGateway) Close() { _ = g.ln.Close() }

func (g *lmeMockGateway) serve() {
	conn, err := g.ln.Accept()
	if err != nil {
		return
	}
	defer conn.Close()

	logon, err := readLMEFrame(conn)
	if err != nil {
		return
	}
	g.frames <- logon
	resp, _ := lme.Encode(lme.Header{MsgType: lme.MsgLogon, SeqNum: 1, CompID: "GW", SendingTime: time.Now()}, map[string]any{
		"NextExpectedMsgSeqNum": uint32(2),
		"HeartbeatInterval":     uint32(30),
	})
	if _, err := conn.Write(resp); err != nil {
		return
	}
	for {
		frame, err := readLMEFrame(conn)
		if err != nil {
			return
		}
		g.frames <- frame
		h, _ := lme.DecodeHeader(frame)
		if h.MsgType == lme.MsgLogout {
			out, _ := lme.Encode(lme.Header{MsgType: lme.MsgLogout, SeqNum: 2, CompID: "GW", SendingTime: time.Now()}, map[string]any{"SessionStatus": uint8(4)})
			_, _ = conn.Write(out)
			return
		}
	}
}

func (g *lmeMockGateway) nextFrame(t *testing.T) []byte {
	t.Helper()
	select {
	case f := <-g.frames:
		return f
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for gateway frame")
		return nil
	}
}

func TestLiveProcessorSendsBinaryOrders(t *testing.T) {
	_, pub := newWorkerTestKey(t)
	gw := newLMEMockGateway(t)
	defer gw.Close()

	const body = `{"MsgType":12,"ClientOrderID":"{ClOrdID}","SecurityID":{SecurityID},"Side":{Side},"OrderQuantity":{Qty},"OrderType":2,"OrderPrice":{Price},"TimeInForce":0,"OrderRestrictions":"D","OrderCapacity":"P","AccountType":3,"OriginationTrader":"{Trader}","InvestmentDecisionWithinFirm":1,"ExecutionWithinFirm":1,"BrokerClientID":"B1"}`
	rules := []modelRuleJSON{
		{ID: "r1", TemplateID: "t1", Field: "ClOrdID", Type: "seq", Params: map[string]any{"prefix": "", "start": 1, "step": 1}},
		{ID: "r2", TemplateID: "t1", Field: "SecurityID", Type: "choice", Params: map[string]any{"values": []any{"1001"}}},
		{ID: "r3", TemplateID: "t1", Field: "Side", Type: "choice", Params: map[string]any{"values": []any{"1"}}},
		{ID: "r4", TemplateID: "t1", Field: "Qty", Type: "int_range", Params: map[string]any{"min": 1, "max": 10}},
		{ID: "r5", TemplateID: "t1", Field: "Price", Type: "decimal_range", Params: map[string]any{"min": 100, "max": 100, "decimals": 6}},
		{ID: "r6", TemplateID: "t1", Field: "Trader", Type: "choice", Params: map[string]any{"values": []any{"T1"}}},
	}

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/mixes/mix-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "mix-1", "name": "bin",
				"items": []any{map[string]any{"template_id": "t1", "weight": 1}},
			})
		case "/api/v1/templates/t1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "t1", "name": "new", "protocol": "lme", "body": body,
			})
		case "/api/v1/templates/t1/rules":
			_ = json.NewEncoder(w).Encode(rules)
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()

	p := &LiveProcessor{
		Client:            &ClaimClient{BaseURL: api.URL, RunID: "run-1", HTTP: api.Client()},
		PublicKeyPEM:      pub,
		DialTimeout:       2 * time.Second,
		LogonTimeout:      2 * time.Second,
		HeartbeatInterval: time.Hour,
	}
	slice := Slice{ID: 1, RunID: "run-1", PlanID: "mix-1", Protocol: "lme", MessageStart: 0, MessageCount: 3, Rate: 0, Seed: 42}
	cred := WorkerCred{ID: "u1", Name: "alice", Endpoint: gw.Addr(), Protocol: "lme", Password: "pw", SenderCompID: "LT"}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := p.Process(ctx, slice, cred); err != nil {
		t.Fatalf("Process: %v", err)
	}

	var got []lme.Header
	for i := 0; i < 5; i++ {
		frame := gw.nextFrame(t)
		if err := lme.ValidateFrame(frame); err != nil {
			t.Fatalf("frame %d invalid: %v", i, err)
		}
		h, err := lme.DecodeHeader(frame)
		if err != nil {
			t.Fatalf("frame %d header: %v", i, err)
		}
		got = append(got, h)
	}
	wantTypes := []uint8{lme.MsgLogon, lme.MsgNewOrder, lme.MsgNewOrder, lme.MsgNewOrder, lme.MsgLogout}
	for i, want := range wantTypes {
		if got[i].MsgType != want {
			t.Fatalf("frame %d type = %d, want %d", i, got[i].MsgType, want)
		}
	}
	for i := 1; i <= 3; i++ {
		if got[i].SeqNum != uint32(i+1) {
			t.Fatalf("frame %d seq = %d, want %d", i, got[i].SeqNum, i+1)
		}
	}
}

type modelRuleJSON struct {
	ID         string         `json:"id"`
	TemplateID string         `json:"template_id"`
	Field      string         `json:"field"`
	Type       string         `json:"type"`
	Params     map[string]any `json:"params"`
}
