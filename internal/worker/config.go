package worker

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	APIBaseURL            string `json:"apiBaseUrl"`
	RunID                 string `json:"runId"`
	WorkerID              string `json:"workerId"`
	PasswordFile          string `json:"passwordFile"`
	LMEPublicKeyFile      string `json:"lmePublicKeyFile"`
	Mode                  string `json:"mode"`
	PollIntervalSeconds   int    `json:"pollIntervalSeconds"`
	SimulateMaxMessages   int64  `json:"simulateMaxMessages"`
	RequestTimeoutSeconds int    `json:"requestTimeoutSeconds"`
}

const (
	defaultMode                  = "simulate"
	defaultPollIntervalSeconds   = 2
	defaultSimulateMaxMessages   = 1000
	defaultRequestTimeoutSeconds = 10
)

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("worker: read config %s: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("worker: parse config %s: %w", path, err)
	}
	return normalizeConfig(cfg, "config "+path)
}

// LoadConfigFromEnv builds a worker config from environment variables. This is
// how Jobs rendered by the orchestrator are configured: no traffic settings
// (endpoints/seed) are passed — those come from the claimed work slice.
func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		APIBaseURL:       os.Getenv("API_BASE_URL"),
		RunID:            os.Getenv("RUN_ID"),
		WorkerID:         os.Getenv("WORKER_ID"),
		PasswordFile:     os.Getenv("WORKER_PASSWORD_FILE"),
		LMEPublicKeyFile: os.Getenv("LME_PUBLIC_KEY_FILE"),
		Mode:             os.Getenv("WORKER_MODE"),
	}
	if v := strings.TrimSpace(os.Getenv("POLL_INTERVAL_SECONDS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.PollIntervalSeconds = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("REQUEST_TIMEOUT_SECONDS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.RequestTimeoutSeconds = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("SIMULATE_MAX_MESSAGES")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			cfg.SimulateMaxMessages = n
		}
	}
	return normalizeConfig(cfg, "environment")
}

func normalizeConfig(cfg Config, source string) (Config, error) {
	cfg.APIBaseURL = strings.TrimSpace(cfg.APIBaseURL)
	cfg.RunID = strings.TrimSpace(cfg.RunID)
	cfg.WorkerID = strings.TrimSpace(cfg.WorkerID)
	cfg.PasswordFile = strings.TrimSpace(cfg.PasswordFile)
	cfg.LMEPublicKeyFile = strings.TrimSpace(cfg.LMEPublicKeyFile)
	cfg.Mode = strings.TrimSpace(cfg.Mode)

	if cfg.APIBaseURL == "" {
		return Config{}, fmt.Errorf("worker: %s: apiBaseUrl is required", source)
	}
	if cfg.RunID == "" {
		return Config{}, fmt.Errorf("worker: %s: runId is required", source)
	}
	if cfg.WorkerID == "" {
		cfg.WorkerID = os.Getenv("POD_NAME")
		if cfg.WorkerID == "" {
			cfg.WorkerID = os.Getenv("HOSTNAME")
		}
	}
	if cfg.Mode == "" {
		cfg.Mode = defaultMode
	}
	if cfg.PollIntervalSeconds <= 0 {
		cfg.PollIntervalSeconds = defaultPollIntervalSeconds
	}
	if cfg.SimulateMaxMessages <= 0 {
		cfg.SimulateMaxMessages = defaultSimulateMaxMessages
	}
	if cfg.RequestTimeoutSeconds <= 0 {
		cfg.RequestTimeoutSeconds = defaultRequestTimeoutSeconds
	}
	return cfg, nil
}

func LoadPassword(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("worker: read password %s: %w", path, err)
	}
	return strings.TrimSpace(string(data)), nil
}
