package worker

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfigFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "worker.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestLoadConfigDefaults(t *testing.T) {
	t.Setenv("POD_NAME", "pod-7")
	t.Setenv("HOSTNAME", "host-7")

	path := writeConfigFile(t, `{"apiBaseUrl":"http://api.example","runId":"run-1"}`)
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig error: %v", err)
	}
	want := Config{
		APIBaseURL:            "http://api.example",
		RunID:                 "run-1",
		WorkerID:              "pod-7",
		Mode:                  "simulate",
		PollIntervalSeconds:   2,
		SimulateMaxMessages:   1000,
		RequestTimeoutSeconds: 10,
	}
	if got != want {
		t.Errorf("Config = %#v, want %#v", got, want)
	}
}

func TestLoadConfigWorkerIDFallsBackToHostname(t *testing.T) {
	t.Setenv("POD_NAME", "")
	t.Setenv("HOSTNAME", "node-1")

	path := writeConfigFile(t, `{"apiBaseUrl":"http://api.example","runId":"run-1"}`)
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig error: %v", err)
	}
	if got.WorkerID != "node-1" {
		t.Errorf("WorkerID = %q, want %q", got.WorkerID, "node-1")
	}
}

func TestLoadConfigOverridesDefaults(t *testing.T) {
	t.Setenv("POD_NAME", "pod-7")

	path := writeConfigFile(t, `{
		"apiBaseUrl":"http://api.example",
		"runId":"run-2",
		"workerId":"explicit",
		"passwordFile":"/tmp/secret",
		"mode":"live",
		"pollIntervalSeconds":7,
		"simulateMaxMessages":42,
		"requestTimeoutSeconds":3
	}`)
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig error: %v", err)
	}
	want := Config{
		APIBaseURL:            "http://api.example",
		RunID:                 "run-2",
		WorkerID:              "explicit",
		PasswordFile:          "/tmp/secret",
		Mode:                  "live",
		PollIntervalSeconds:   7,
		SimulateMaxMessages:   42,
		RequestTimeoutSeconds: 3,
	}
	if got != want {
		t.Errorf("Config = %#v, want %#v", got, want)
	}
}

func TestLoadConfigRequiresAPIBaseURLAndRunID(t *testing.T) {
	cases := map[string]string{
		"missing apiBaseUrl": `{"runId":"run-1"}`,
		"blank apiBaseUrl":   `{"apiBaseUrl":"  ","runId":"run-1"}`,
		"missing runId":      `{"apiBaseUrl":"http://api.example"}`,
		"blank runId":        `{"apiBaseUrl":"http://api.example","runId":" "}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeConfigFile(t, body)
			if _, err := LoadConfig(path); err == nil {
				t.Error("LoadConfig = nil error, want error")
			}
		})
	}
}

func TestLoadConfigInvalidJSON(t *testing.T) {
	path := writeConfigFile(t, `{`)
	if _, err := LoadConfig(path); err == nil {
		t.Error("LoadConfig = nil error, want error")
	}
}

func TestLoadConfigMissingFile(t *testing.T) {
	if _, err := LoadConfig(filepath.Join(t.TempDir(), "absent.json")); err == nil {
		t.Error("LoadConfig = nil error, want error")
	}
}

func TestLoadPasswordEmptyPath(t *testing.T) {
	got, err := LoadPassword("")
	if err != nil {
		t.Fatalf("LoadPassword error: %v", err)
	}
	if got != "" {
		t.Errorf("LoadPassword = %q, want empty", got)
	}
}

func TestLoadPasswordTrimsWhitespace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(path, []byte("  s3cret \n"), 0o600); err != nil {
		t.Fatalf("write password: %v", err)
	}
	got, err := LoadPassword(path)
	if err != nil {
		t.Fatalf("LoadPassword error: %v", err)
	}
	if got != "s3cret" {
		t.Errorf("LoadPassword = %q, want %q", got, "s3cret")
	}
}

func TestLoadPasswordMissingFile(t *testing.T) {
	if _, err := LoadPassword(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Error("LoadPassword = nil error, want error")
	}
}

func TestLoadConfigFromEnv(t *testing.T) {
	t.Setenv("API_BASE_URL", "http://api.example")
	t.Setenv("RUN_ID", "run-1")
	t.Setenv("WORKER_ID", "")
	t.Setenv("POD_NAME", "pod-1")
	t.Setenv("HOSTNAME", "host-1")
	t.Setenv("WORKER_MODE", "simulate")
	t.Setenv("POLL_INTERVAL_SECONDS", "5")
	t.Setenv("REQUEST_TIMEOUT_SECONDS", "7")
	t.Setenv("SIMULATE_MAX_MESSAGES", "50")
	t.Setenv("WORKER_PASSWORD_FILE", "")

	got, err := LoadConfigFromEnv()
	if err != nil {
		t.Fatalf("LoadConfigFromEnv error: %v", err)
	}
	want := Config{
		APIBaseURL:            "http://api.example",
		RunID:                 "run-1",
		WorkerID:              "pod-1",
		Mode:                  "simulate",
		PollIntervalSeconds:   5,
		SimulateMaxMessages:   50,
		RequestTimeoutSeconds: 7,
	}
	if got != want {
		t.Errorf("Config = %#v, want %#v", got, want)
	}
}

func TestLoadConfigFromEnvRequiresAPIAndRun(t *testing.T) {
	t.Setenv("API_BASE_URL", "")
	t.Setenv("RUN_ID", "")
	if _, err := LoadConfigFromEnv(); err == nil {
		t.Fatal("expected error for missing API_BASE_URL/RUN_ID")
	}
}
