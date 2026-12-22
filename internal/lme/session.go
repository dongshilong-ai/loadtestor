package lme

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// Config describes a binary session.
type Config struct {
	Endpoint          string
	CompID            string
	Password          string
	PublicKeyPEM      []byte
	HeartbeatInterval time.Duration
	DialTimeout       time.Duration
	LogonTimeout      time.Duration
	Now               func() time.Time
	Dialer            func(ctx context.Context, network, addr string) (net.Conn, error)
}

// Session is a TCP connection to the binary gateway. Send is safe for
// concurrent use (the driver and heartbeat loop both use it).
type Session struct {
	cfg Config
	now func() time.Time

	writeMu sync.Mutex
	mu      sync.Mutex
	conn    net.Conn
	seq     uint32
	nextIn  uint32
	readErr error
	closed  bool
	done    chan struct{}
	doneSet bool
	wg      sync.WaitGroup
}

// Dial connects, sends Logon and waits for the gateway's Logon response.
func Dial(ctx context.Context, cfg Config) (*Session, error) {
	if cfg.Endpoint == "" {
		return nil, fmt.Errorf("lme: endpoint is required")
	}
	if cfg.CompID == "" {
		return nil, fmt.Errorf("lme: CompID is required")
	}
	if cfg.Password != "" && len(cfg.PublicKeyPEM) == 0 {
		return nil, fmt.Errorf("lme: RSA public key is required to log on")
	}
	s := &Session{cfg: cfg}
	if cfg.Now != nil {
		s.now = cfg.Now
	} else {
		s.now = time.Now
	}
	if err := s.connect(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Session) connect(ctx context.Context) error {
	dialer := s.cfg.Dialer
	if dialer == nil {
		timeout := s.cfg.DialTimeout
		if timeout <= 0 {
			timeout = 5 * time.Second
		}
		d := &net.Dialer{Timeout: timeout}
		dialer = d.DialContext
	}
	conn, err := dialer(ctx, "tcp", s.cfg.Endpoint)
	if err != nil {
		return fmt.Errorf("lme: dial %s: %w", s.cfg.Endpoint, err)
	}

	logonCh := make(chan error, 1)
	done := make(chan struct{})

	s.mu.Lock()
	s.conn = conn
	s.seq = 1
	s.nextIn = 1
	s.readErr = nil
	s.closed = false
	s.done = done
	s.doneSet = false
	s.mu.Unlock()

	s.wg.Add(2)
	go s.readLoop(conn, logonCh, done)
	go s.heartbeatLoop(done)

	interval := s.cfg.HeartbeatInterval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	vals := map[string]any{
		"NextExpectedMsgSeqNum": uint32(1),
		"HeartbeatInterval":     uint32(interval / time.Second),
	}
	if interval < time.Second {
		vals["HeartbeatInterval"] = uint32(1)
	}
	if s.cfg.Password != "" {
		enc, err := EncryptPassword(s.cfg.PublicKeyPEM, s.cfg.Password, s.now())
		if err != nil {
			s.forceClose()
			return err
		}
		vals["Password"] = enc
	}
	if err := s.sendFrame(MsgLogon, vals); err != nil {
		s.forceClose()
		return fmt.Errorf("lme: send logon: %w", err)
	}

	timeout := s.cfg.LogonTimeout
	if timeout <= 0 {
		timeout = s.cfg.DialTimeout
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-logonCh:
		if err != nil {
			s.forceClose()
			return err
		}
		return nil
	case <-timer.C:
		s.forceClose()
		return fmt.Errorf("lme: logon timed out after %s", timeout)
	case <-ctx.Done():
		s.forceClose()
		return ctx.Err()
	}
}

// Send encodes a JSON field map and writes the resulting frame.
func (s *Session) Send(msg string) error {
	mt, vals, err := DecodeValues([]byte(msg))
	if err != nil {
		return err
	}
	return s.sendFrame(mt, vals)
}

// Reconnect drops the current connection and establishes a new session.
func (s *Session) Reconnect(ctx context.Context) error {
	s.forceClose()
	s.wg.Wait()
	return s.connect(ctx)
}

// Close logs out (best effort) and releases the connection.
func (s *Session) Close() error {
	s.mu.Lock()
	conn := s.conn
	closed := s.closed
	seq := s.seq
	s.closed = true
	s.mu.Unlock()

	if !closed && conn != nil {
		s.writeMu.Lock()
		frame, err := Encode(Header{MsgType: MsgLogout, SeqNum: seq, CompID: s.cfg.CompID, SendingTime: s.now()}, nil)
		if err == nil {
			_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
			_, _ = conn.Write(frame)
			_ = conn.SetWriteDeadline(time.Time{})
		}
		s.writeMu.Unlock()
	}
	s.forceClose()
	s.wg.Wait()
	return nil
}

func (s *Session) sendFrame(mt uint8, vals map[string]any) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	s.mu.Lock()
	conn := s.conn
	if conn == nil || s.readErr != nil || s.closed {
		s.mu.Unlock()
		return ErrDisconnected
	}
	seq := s.seq
	s.mu.Unlock()

	frame, err := Encode(Header{MsgType: mt, SeqNum: seq, CompID: s.cfg.CompID, SendingTime: s.now()}, vals)
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.seq = seq + 1
	s.mu.Unlock()

	if _, err := conn.Write(frame); err != nil {
		s.setReadErr(err)
		_ = conn.Close()
		return ErrDisconnected
	}
	return nil
}

func (s *Session) readLoop(conn net.Conn, logonCh chan<- error, done <-chan struct{}) {
	defer s.wg.Done()
	defer conn.Close()

	for {
		frame, err := readFrame(conn)
		if err != nil {
			if !isClosed(done) {
				s.setReadErr(err)
				signalLogon(logonCh, err)
			}
			return
		}
		if err := ValidateFrame(frame); err != nil {
			s.setReadErr(err)
			signalLogon(logonCh, err)
			return
		}
		h, err := DecodeHeader(frame)
		if err != nil {
			s.setReadErr(err)
			signalLogon(logonCh, err)
			return
		}

		s.mu.Lock()
		s.nextIn = h.SeqNum + 1
		s.mu.Unlock()

		switch h.MsgType {
		case MsgLogon:
			signalLogon(logonCh, nil)
		case MsgLogout:
			if status := messageStatus(frame, schemas[MsgLogout]); status != 0 {
				signalLogon(logonCh, fmt.Errorf("lme: logon rejected with session status %d", status))
			}
			s.setReadErr(io.EOF)
			return
		case MsgTestRequest:
			id := fieldString(frame, schemas[MsgTestRequest], "TestRequestID")
			if err := s.sendFrame(MsgHeartbeat, map[string]any{"ReferenceTestRequestID": id}); err != nil {
				return
			}
		}
	}
}

func (s *Session) heartbeatLoop(done <-chan struct{}) {
	defer s.wg.Done()
	interval := s.cfg.HeartbeatInterval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := s.sendFrame(MsgHeartbeat, nil); err != nil {
				return
			}
		}
	}
}

func (s *Session) setReadErr(err error) {
	s.mu.Lock()
	if s.readErr == nil {
		s.readErr = err
	}
	s.mu.Unlock()
}

func (s *Session) forceClose() {
	s.mu.Lock()
	conn := s.conn
	s.conn = nil
	done := s.done
	closeDone := !s.doneSet && done != nil
	if closeDone {
		s.doneSet = true
	}
	s.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
	if closeDone {
		close(done)
	}
}

func signalLogon(ch chan<- error, err error) {
	select {
	case ch <- err:
	default:
	}
}

func readFrame(r io.Reader) ([]byte, error) {
	var head [3]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	if head[0] != stx {
		return nil, fmt.Errorf("lme: invalid start of message %#x", head[0])
	}
	length := int(binary.LittleEndian.Uint16(head[1:3]))
	if length < headerLen+checksumLen {
		return nil, fmt.Errorf("lme: frame length %d is too short", length)
	}
	frame := make([]byte, length)
	copy(frame, head[:])
	if _, err := io.ReadFull(r, frame[3:]); err != nil {
		return nil, err
	}
	return frame, nil
}

func isClosed(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

func fieldSize(f fieldSpec) int {
	switch f.Type {
	case typeChar, typeUInt8, typeInt8:
		return 1
	case typeUInt16, typeInt16:
		return 2
	case typeUInt32, typeInt32:
		return 4
	case typeString:
		return f.Size
	case typeUInt64, typeInt64, typePrice, typeTimestamp:
		return 8
	default:
		return 0
	}
}

// fieldOffset returns the byte offset of a field inside a frame body.
func fieldOffset(frame []byte, sch *schema, name string) (int, bool) {
	f, ok := sch.byName[name]
	if !ok {
		return 0, false
	}
	if frame[37+f.BP/8]&(1<<(7-uint(f.BP%8))) == 0 {
		return 0, false
	}
	off := headerLen
	for _, other := range sch.fields {
		if other.BP >= f.BP {
			break
		}
		if frame[37+other.BP/8]&(1<<(7-uint(other.BP%8))) == 0 {
			continue
		}
		off += fieldSize(other)
	}
	return off, true
}

func messageStatus(frame []byte, sch *schema) uint8 {
	off, ok := fieldOffset(frame, sch, "SessionStatus")
	if !ok {
		return 0
	}
	return frame[off]
}

func fieldString(frame []byte, sch *schema, name string) string {
	f, ok := sch.byName[name]
	if !ok {
		return ""
	}
	off, ok := fieldOffset(frame, sch, name)
	if !ok {
		return ""
	}
	buf := frame[off : off+f.Size]
	for i, b := range buf {
		if b == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}
