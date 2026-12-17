package worker

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type Config struct {
	APIBaseURL            string `json:"apiBaseUrl"`
	RunID                 string `json:"runId"`
	WorkerID              string `json:"workerId"`
	PasswordFile          string `json:"passwordFile"`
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

	cfg.APIBaseURL = strings.TrimSpace(cfg.APIBaseURL)
	cfg.RunID = strings.TrimSpace(cfg.RunID)
	cfg.WorkerID = strings.TrimSpace(cfg.WorkerID)
	cfg.PasswordFile = strings.TrimSpace(cfg.PasswordFile)
	cfg.Mode = strings.TrimSpace(cfg.Mode)

	if cfg.APIBaseURL == "" {
		return Config{}, fmt.Errorf("worker: config %s: apiBaseUrl is required", path)
	}
	if cfg.RunID == "" {
		return Config{}, fmt.Errorf("worker: config %s: runId is required", path)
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
