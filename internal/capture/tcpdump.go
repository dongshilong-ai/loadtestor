package capture

import (
	"errors"
	"fmt"
	"net"
	"path"
	"sort"
	"strconv"
	"strings"
)

// BuildArgs returns the tcpdump argv for capturing traffic to/from the gateway endpoints.
func BuildArgs(endpoints []string, dir string, rotateMB int) ([]string, error) {
	if len(endpoints) == 0 {
		return nil, fmt.Errorf("capture: endpoints must not be empty")
	}
	if dir == "" {
		return nil, fmt.Errorf("capture: output directory must not be empty")
	}
	if rotateMB <= 0 {
		return nil, fmt.Errorf("capture: rotateMB must be positive, got %d", rotateMB)
	}

	hostSet := make(map[string]struct{})
	portSet := make(map[string]struct{})
	for _, raw := range endpoints {
		ep := strings.TrimSpace(raw)
		if ep == "" {
			return nil, fmt.Errorf("capture: endpoint must not be empty")
		}

		host, port, err := net.SplitHostPort(ep)
		if err != nil {
			var addrErr *net.AddrError
			if errors.As(err, &addrErr) && addrErr.Err == "missing port in address" {
				host, port = ep, ""
			} else {
				return nil, fmt.Errorf("capture: invalid endpoint %q: %w", ep, err)
			}
		}
		if host == "" {
			return nil, fmt.Errorf("capture: endpoint %q has empty host", ep)
		}
		if port != "" {
			n, err := strconv.Atoi(port)
			if err != nil || n < 1 || n > 65535 {
				return nil, fmt.Errorf("capture: endpoint %q has invalid port %q", ep, port)
			}
		}

		hostSet[host] = struct{}{}
		if port != "" {
			portSet[port] = struct{}{}
		}
	}
	if len(hostSet) == 0 {
		return nil, fmt.Errorf("capture: no valid hosts in endpoints")
	}

	hosts := sortedKeys(hostSet)
	ports := sortedKeys(portSet)

	hostClauses := make([]string, len(hosts))
	for i, h := range hosts {
		hostClauses[i] = "host " + h
	}
	filter := "(" + strings.Join(hostClauses, " or ") + ")"
	if len(ports) > 0 {
		portClauses := make([]string, len(ports))
		for i, p := range ports {
			portClauses[i] = "port " + p
		}
		filter += " and (" + strings.Join(portClauses, " or ") + ")"
	}

	// tcpdump runs in the Linux sidecar even when the API runs on Windows.
	output := path.Join(strings.ReplaceAll(dir, "\\", "/"), "part.pcap")
	return []string{
		"tcpdump", "-i", "any", "-nn", "-s", "0", "-B", "4096",
		"-C", strconv.Itoa(rotateMB), "-w", output,
		filter,
	}, nil
}

func sortedKeys(set map[string]struct{}) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
