package capture

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildArgsValid(t *testing.T) {
	got, err := BuildArgs([]string{"10.0.0.1:9000", "10.0.0.2:9000"}, "/captures", 100)
	if err != nil {
		t.Fatalf("BuildArgs() error = %v", err)
	}

	want := []string{
		"tcpdump", "-i", "any", "-nn", "-s", "0", "-B", "4096",
		"-C", "100", "-w", "/captures/part.pcap",
		"(host 10.0.0.1 or host 10.0.0.2) and (port 9000)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BuildArgs() = %q, want %q", got, want)
	}
}

func TestBuildArgsFlagsInOrder(t *testing.T) {
	got, err := BuildArgs([]string{"10.0.0.1:9000"}, "/tmp", 42)
	if err != nil {
		t.Fatalf("BuildArgs() error = %v", err)
	}

	wantPrefix := []string{"tcpdump", "-i", "any", "-nn", "-s", "0", "-B", "4096", "-C", "42", "-w", "/tmp/part.pcap"}
	if !reflect.DeepEqual(got[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("BuildArgs() prefix = %q, want %q", got[:len(wantPrefix)], wantPrefix)
	}
	filter := got[len(got)-1]
	if !strings.Contains(filter, "host 10.0.0.1") || !strings.Contains(filter, "port 9000") {
		t.Fatalf("filter = %q, want host and port clauses", filter)
	}
}

func TestBuildArgsSidecarPath(t *testing.T) {
	for _, dir := range []string{"/captures/run 1/", "\\captures\\run 1", "/captures\\run 1/"} {
		args, err := BuildArgs([]string{"gateway:9000"}, dir, 10)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := args[len(args)-2], "/captures/run 1/part.pcap"; got != want {
			t.Errorf("capture directory %q produced %q, want %q", dir, got, want)
		}
	}
}

func TestBuildArgsHostWithoutPort(t *testing.T) {
	got, err := BuildArgs([]string{"10.0.0.5"}, "out", 10)
	if err != nil {
		t.Fatalf("BuildArgs() error = %v", err)
	}

	filter := got[len(got)-1]
	if filter != "(host 10.0.0.5)" {
		t.Fatalf("filter = %q, want %q", filter, "(host 10.0.0.5)")
	}
	if strings.Contains(filter, "port") {
		t.Fatalf("filter = %q, want no port clause", filter)
	}
}

func TestBuildArgsErrors(t *testing.T) {
	tests := []struct {
		name      string
		endpoints []string
		dir       string
		rotateMB  int
	}{
		{name: "nil endpoints", endpoints: nil, dir: "/tmp", rotateMB: 1},
		{name: "empty endpoints", endpoints: []string{}, dir: "/tmp", rotateMB: 1},
		{name: "empty dir", endpoints: []string{"10.0.0.1:9000"}, dir: "", rotateMB: 1},
		{name: "zero rotate", endpoints: []string{"10.0.0.1:9000"}, dir: "/tmp", rotateMB: 0},
		{name: "negative rotate", endpoints: []string{"10.0.0.1:9000"}, dir: "/tmp", rotateMB: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := BuildArgs(tt.endpoints, tt.dir, tt.rotateMB); err == nil {
				t.Fatalf("BuildArgs(%v, %q, %d) error = nil, want error", tt.endpoints, tt.dir, tt.rotateMB)
			}
		})
	}
}

func TestBuildArgsInvalidEndpoints(t *testing.T) {
	tests := []struct {
		name      string
		endpoints []string
	}{
		{name: "empty string", endpoints: []string{""}},
		{name: "whitespace", endpoints: []string{"   "}},
		{name: "empty host", endpoints: []string{":9000"}},
		{name: "non-numeric port", endpoints: []string{"host:abc"}},
		{name: "zero port", endpoints: []string{"host:0"}},
		{name: "out-of-range port", endpoints: []string{"host:70000"}},
		{name: "empty host among valid", endpoints: []string{"10.0.0.1:9000", ":9000"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := BuildArgs(tt.endpoints, "/tmp", 1); err == nil {
				t.Fatalf("BuildArgs(%v) error = nil, want error", tt.endpoints)
			}
		})
	}
}

func TestBuildArgsValidEndpointStillOK(t *testing.T) {
	got, err := BuildArgs([]string{"10.0.0.1:9000"}, "/tmp", 1)
	if err != nil {
		t.Fatalf("BuildArgs() error = %v", err)
	}
	if filter := got[len(got)-1]; filter != "(host 10.0.0.1) and (port 9000)" {
		t.Fatalf("filter = %q, want %q", filter, "(host 10.0.0.1) and (port 9000)")
	}
}

func TestBuildArgsDedupesAndSorts(t *testing.T) {
	got, err := BuildArgs([]string{"b:9000", "a:9000", "a:8000", "b:9000", "a:9000"}, "/tmp", 1)
	if err != nil {
		t.Fatalf("BuildArgs() error = %v", err)
	}

	wantFilter := "(host a or host b) and (port 8000 or port 9000)"
	if filter := got[len(got)-1]; filter != wantFilter {
		t.Fatalf("filter = %q, want %q", filter, wantFilter)
	}

	again, err := BuildArgs([]string{"a:9000", "b:8000", "a:8000", "b:9000"}, "/tmp", 1)
	if err != nil {
		t.Fatalf("BuildArgs() second call error = %v", err)
	}
	if !reflect.DeepEqual(got, again) {
		t.Fatalf("BuildArgs() not deterministic: %q vs %q", got, again)
	}
}
