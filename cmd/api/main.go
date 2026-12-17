package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"example.com/loadtest/internal/api"
	"example.com/loadtest/internal/config"
	"example.com/loadtest/internal/coordinator"
	"example.com/loadtest/internal/store"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx := context.Background()
	db, err := store.Open(ctx, cfg.PgDSN)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	if err := db.Migrate(ctx); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	workerImage := cfg.WorkerImage
	if workerImage == "" {
		workerImage = "loadtest/worker:dev"
	}
	coord := &coordinator.Coordinator{
		Ork: coordinator.NoopOrchestrator{},
		Options: coordinator.Options{
			Namespace:    envOr("POD_NAMESPACE", "loadtest"),
			WorkerImage:  workerImage,
			CaptureImage: envOr("CAPTURE_IMAGE", "loadtest/capture:dev"),
			PVCName:      envOr("PVC_NAME", "loadtest-captures"),
			CaptureDir:   cfg.CaptureDir,
		},
	}

	router := api.NewRouterWithRuns(db, coord)
	if err := http.ListenAndServe(":"+cfg.Port, router); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
