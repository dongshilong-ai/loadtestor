package sessiontest

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

const soh = "\x01"

// Target describes a worker credential to validate.
type Target struct {
	Name         string
	Endpoint     string
	Protocol     string
	Password     string
	SenderCompID string
	TargetCompID string
}

// Step is one validation stage. Status is "ok", "fail" or "skipped".
type Step struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

const (
	statusOK      = "ok"
	statusFail    = "fail"
	statusSkipped = "skipped"
)

// Test runs connectivity, logon and logoff checks against a target. It always
// returns three steps in that order.
func Test(ctx context.Context, t Target, dialTimeout time.Duration) []Step {
	if dialTimeout <= 0 {
		dialTimeout = 5 * time.Second
	}
	dialer := &net.Dialer{Timeout: dialTimeout}

	steps := make([]Step, 0, 3)

	conn, err := dialer.DialContext(ctx, "tcp", t.Endpoint)
	if err != nil {
		steps = append(steps, Step{Name: "Connectivity", Status: statusFail, Detail: err.Error()})
	} else {
		steps = append(steps, Step{Name: "Connectivity", Status: statusOK, Detail: "connected to " + t.Endpoint})
		_ = conn.Close()
	}

	var session net.Conn
	protocol := normalizeProtocol(t.Protocol)

	switch {
	case protocol != "fix":
		steps = append(steps, Step{Name: "Login", Status: statusSkipped, Detail: "binary session client not configured"})
	case t.SenderCompID == "" || t.TargetCompID == "":
		steps = append(steps, Step{Name: "Login", Status: statusSkipped, Detail: "sender/target comp IDs required for FIX logon test"})
	default:
		session, err = dialer.DialContext(ctx, "tcp", t.Endpoint)
		if err != nil {
			steps = append(steps, Step{Name: "Login", Status: statusFail, Detail: "dial: " + err.Error()})
			break
		}
		_ = session.SetDeadline(time.Now().Add(dialTimeout))
		if err := writeLogon(session, t); err != nil {
			steps = append(steps, Step{Name: "Login", Status: statusFail, Detail: "write logon: " + err.Error()})
			_ = session.Close()
			session = nil
			break
		}
		if _, err := readForMsgType(session, "A", dialTimeout); err != nil {
			steps = append(steps, Step{Name: "Login", Status: statusFail, Detail: err.Error()})
			_ = session.Close()
			session = nil
			break
		}
		steps = append(steps, Step{Name: "Login", Status: statusOK, Detail: "logon accepted (35=A)"})
	}

	if session == nil {
		detail := "login not established"
		if protocol != "fix" {
			detail = "binary session client not configured"
		}
		steps = append(steps, Step{Name: "Logoff", Status: statusSkipped, Detail: detail})
		return steps
	}
	defer session.Close()

	_ = session.SetDeadline(time.Now().Add(dialTimeout))
	if err := writeLogout(session, t); err != nil {
		steps = append(steps, Step{Name: "Logoff", Status: statusFail, Detail: "write logout: " + err.Error()})
		return steps
	}
	if _, err := readForMsgType(session, "5", dialTimeout); err != nil {
		steps = append(steps, Step{Name: "Logoff", Status: statusFail, Detail: err.Error()})
		return steps
	}
	steps = append(steps, Step{Name: "Logoff", Status: statusOK, Detail: "logout accepted (35=5)"})
	return steps
}

func normalizeProtocol(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "fix":
		return "fix"
	case "lme", "bin":
		return "bin"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func timestamp() string {
	return time.Now().UTC().Format("20060102-15:04:05.000")
}

// encode builds a minimal FIX 4.2 message with a valid 9= body length and 10=
// checksum. fields are appended after the standard 35/34 header.
func encode(msgType, seq string, fields [][2]string) string {
	body := "35=" + msgType + soh + "34=" + seq + soh
	for _, f := range fields {
		body += f[0] + "=" + f[1] + soh
	}
	head := "8=FIX.4.2" + soh + "9=" + strconv.Itoa(len(body)) + soh
	msg := head + body
	sum := 0
	for i := 0; i < len(msg); i++ {
		sum += int(msg[i])
	}
	return msg + "10=" + fmt.Sprintf("%03d", sum%256) + soh
}

func writeLogon(w net.Conn, t Target) error {
	_, err := w.Write([]byte(encode("A", "1", [][2]string{
		{"49", t.SenderCompID},
		{"56", t.TargetCompID},
		{"52", timestamp()},
		{"98", "0"},
		{"108", "30"},
		{"553", t.Name},
		{"554", t.Password},
	})))
	return err
}

func writeLogout(w net.Conn, t Target) error {
	_, err := w.Write([]byte(encode("5", "2", [][2]string{
		{"49", t.SenderCompID},
		{"56", t.TargetCompID},
		{"52", timestamp()},
	})))
	return err
}

// readForMsgType reads FIX messages until one with the wanted 35 value arrives
// or the deadline passes.
func readForMsgType(conn net.Conn, want string, timeout time.Duration) (map[int]string, error) {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	r := bufio.NewReader(conn)
	for {
		fields, err := readMessage(r)
		if err != nil {
			return nil, fmt.Errorf("no %s response: %w", msgName(want), err)
		}
		if fields[35] == want {
			return fields, nil
		}
	}
}

func readMessage(r *bufio.Reader) (map[int]string, error) {
	fields := map[int]string{}
	for {
		field, err := r.ReadString(soh[0])
		if err != nil {
			return fields, err
		}
		field = strings.TrimSuffix(field, soh)
		if field == "" {
			continue
		}
		tagText, val, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		tag, err := strconv.Atoi(tagText)
		if err != nil {
			continue
		}
		fields[tag] = val
		if tag == 10 {
			return fields, nil
		}
	}
}

func msgName(msgType string) string {
	if msgType == "A" {
		return "logon"
	}
	return "logout"
}
