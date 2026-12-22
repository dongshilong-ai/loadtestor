package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"example.com/loadtest/internal/worker"
)

func main() {
	if path := os.Getenv("WORKER_CONFIG"); path != "" {
		os.Exit(runClaimWorkerFromFile(path))
	}
	if strings.TrimSpace(os.Getenv("API_BASE_URL")) != "" || strings.TrimSpace(os.Getenv("RUN_ID")) != "" {
		os.Exit(runClaimWorkerFromEnv())
	}
	os.Exit(runLegacyShard())
}

func runClaimWorkerFromFile(path string) int {
	cfg, err := worker.LoadConfig(path)
	if err != nil {
		log.Printf("load worker config: %v", err)
		return 2
	}
	return runClaimWorker(cfg)
}

func runClaimWorkerFromEnv() int {
	cfg, err := worker.LoadConfigFromEnv()
	if err != nil {
		log.Printf("load worker config: %v", err)
		return 2
	}
	return runClaimWorker(cfg)
}

func runClaimWorker(cfg worker.Config) int {
	password, err := worker.LoadPassword(cfg.PasswordFile)
	if err != nil {
		log.Printf("load worker password: %v", err)
		return 2
	}
	log.Printf("worker config: run=%s worker=%s mode=%s password_bytes=%d",
		cfg.RunID, cfg.WorkerID, cfg.Mode, len(password))

	client := &worker.ClaimClient{
		BaseURL: cfg.APIBaseURL,
		RunID:   cfg.RunID,
		HTTP:    &http.Client{Timeout: time.Duration(cfg.RequestTimeoutSeconds) * time.Second},
	}

	var lmePublicKey []byte
	if cfg.Mode == "live" && cfg.LMEPublicKeyFile != "" {
		lmePublicKey, err = os.ReadFile(cfg.LMEPublicKeyFile)
		if err != nil {
			log.Printf("load LME public key: %v", err)
			return 2
		}
	}

	var proc worker.Processor
	if cfg.Mode == "live" {
		proc = &worker.LiveProcessor{
			MaxMessages:       0,
			Client:            client,
			PublicKeyPEM:      lmePublicKey,
			DialTimeout:       5 * time.Second,
			LogonTimeout:      10 * time.Second,
			HeartbeatInterval: 30 * time.Second,
		}
	} else {
		proc = &worker.SimulatedProcessor{MaxMessages: cfg.SimulateMaxMessages}
	}

	runner := &worker.Runner{
		Client:       client,
		WorkerID:     cfg.WorkerID,
		Processor:    proc,
		PollInterval: time.Duration(cfg.PollIntervalSeconds) * time.Second,
		Password:     password,
		Mode:         cfg.Mode,
	}

	processed, err := runner.Run(context.Background())
	if err != nil {
		log.Printf("worker run: %v (processed %d)", err, processed)
		return 1
	}
	log.Printf("worker processed %d slices", processed)
	return 0
}

func runLegacyShard() int {
	raw := os.Getenv("WORKER_SPEC")
	if raw == "" {
		log.Printf("usage: WORKER_CONFIG=<worker config json> worker | API_BASE_URL=.. RUN_ID=.. worker | WORKER_SPEC=<shard json or shards file> worker")
		return 2
	}

	completionIndex := 0
	if rawIndex := os.Getenv("JOB_COMPLETION_INDEX"); rawIndex != "" {
		idx, err := strconv.Atoi(rawIndex)
		if err != nil {
			log.Printf("parse JOB_COMPLETION_INDEX %q: %v", rawIndex, err)
			return 2
		}
		completionIndex = idx
	}

	shard, err := worker.LoadShard(raw, completionIndex)
	if err != nil {
		log.Printf("load worker shard: %v", err)
		return 2
	}

	// TODO: wire Session to the in-house FIX/LME client and build MixRenderer
	// from the run config.
	// TODO: once the real session wiring lands, set driver.Sink =
	// worker.HTTPEventSink(apiBaseURL, runID, shardID) using API_BASE_URL,
	// RUN_ID and JOB_COMPLETION_INDEX from the environment.
	log.Printf("worker shard: run=%s id=%d start=%d count=%d rate=%.2f seed=%d",
		shard.RunID, shard.ID, shard.StartIndex, shard.Count, shard.Rate, shard.Seed)
	return 0
}
