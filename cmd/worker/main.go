package main

import (
	"encoding/json"
	"log"
	"os"

	"example.com/loadtest/internal/model"
)

func main() {
	raw := os.Getenv("WORKER_SPEC")
	if raw == "" {
		log.Printf("usage: WORKER_SPEC=<shard json> worker")
		os.Exit(2)
	}

	var shard model.Shard
	if err := json.Unmarshal([]byte(raw), &shard); err != nil {
		log.Fatalf("parse WORKER_SPEC: %v", err)
	}

	// TODO: wire Session to the in-house FIX/LME client and build MixRenderer
	// from the run config.
	// TODO: once the real session wiring lands, set driver.Sink =
	// worker.HTTPEventSink(apiBaseURL, runID, shardID) using API_BASE_URL,
	// RUN_ID and JOB_COMPLETION_INDEX from the environment.
	log.Printf("worker shard: run=%s id=%d start=%d count=%d rate=%.2f seed=%d",
		shard.RunID, shard.ID, shard.StartIndex, shard.Count, shard.Rate, shard.Seed)
}
