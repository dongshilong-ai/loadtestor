package main

import (
	"log"
	"os"
	"strconv"

	"example.com/loadtest/internal/worker"
)

func main() {
	raw := os.Getenv("WORKER_SPEC")
	if raw == "" {
		log.Printf("usage: WORKER_SPEC=<shard json or shards file> worker")
		os.Exit(2)
	}

	completionIndex := 0
	if rawIndex := os.Getenv("JOB_COMPLETION_INDEX"); rawIndex != "" {
		idx, err := strconv.Atoi(rawIndex)
		if err != nil {
			log.Printf("parse JOB_COMPLETION_INDEX %q: %v", rawIndex, err)
			os.Exit(2)
		}
		completionIndex = idx
	}

	shard, err := worker.LoadShard(raw, completionIndex)
	if err != nil {
		log.Printf("load worker shard: %v", err)
		os.Exit(2)
	}

	// TODO: wire Session to the in-house FIX/LME client and build MixRenderer
	// from the run config.
	// TODO: once the real session wiring lands, set driver.Sink =
	// worker.HTTPEventSink(apiBaseURL, runID, shardID) using API_BASE_URL,
	// RUN_ID and JOB_COMPLETION_INDEX from the environment.
	log.Printf("worker shard: run=%s id=%d start=%d count=%d rate=%.2f seed=%d",
		shard.RunID, shard.ID, shard.StartIndex, shard.Count, shard.Rate, shard.Seed)
}
