package capture

import (
	"fmt"
	"net"
	"path/filepath"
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
	for _, ep := range endpoints {
		host, port, err := net.SplitHostPort(ep)
		if err != nil {
			host, port = ep, ""
		}
		if host != "" {
			hostSet[host] = struct{}{}
		}
		if port != "" {
			portSet[port] = struct{}{}
		}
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

	return []string{
		"tcpdump", "-i", "any", "-nn", "-s", "0", "-B", "4096",
		"-C", strconv.Itoa(rotateMB), "-w", filepath.Join(dir, "part.pcap"),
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
