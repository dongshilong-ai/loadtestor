package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"example.com/loadtest/internal/api"
	"example.com/loadtest/internal/config"
	"example.com/loadtest/internal/coordinator"
	"example.com/loadtest/internal/seed"
	"example.com/loadtest/internal/store"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// newOrchestrator builds the configured JobOrchestrator. A requested Kubernetes
// orchestrator that cannot be initialized falls back to the no-op one so the
// API still boots.
func newOrchestrator() coordinator.JobOrchestrator {
	if envOr("ORCHESTRATOR", "noop") != "k8s" {
		return coordinator.NoopOrchestrator{}
	}

	cfg, err := rest.InClusterConfig()
	if err != nil {
		cfg, err = clientcmd.BuildConfigFromFlags("", os.Getenv("KUBECONFIG"))
	}
	if err != nil {
		log.Printf("k8s orchestrator config: %v; falling back to noop", err)
		return coordinator.NoopOrchestrator{}
	}

	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		log.Printf("k8s orchestrator client: %v; falling back to noop", err)
		return coordinator.NoopOrchestrator{}
	}
	return coordinator.NewK8sOrchestrator(client)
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
	if cfg.SeedDefaults {
		messages, rules, err := seed.LoadDefaults(ctx, db)
		if err != nil {
			log.Fatalf("seed defaults: %v", err)
		}
		if messages > 0 || rules > 0 {
			log.Printf("seeded defaults: %d messages, %d rules", messages, rules)
		}
	}

	workerImage := cfg.WorkerImage
	if workerImage == "" {
		workerImage = "loadtest/worker:dev"
	}
	coord := &coordinator.Coordinator{
		Ork: newOrchestrator(),
		Options: coordinator.Options{
			Namespace:              envOr("POD_NAMESPACE", "loadtest"),
			WorkerImage:            workerImage,
			CaptureImage:           envOr("CAPTURE_IMAGE", "loadtest/capture:dev"),
			PVCName:                envOr("PVC_NAME", "loadtest-captures"),
			CaptureDir:             cfg.CaptureDir,
			APIBaseURL:             envOr("API_BASE_URL", "http://loadtest-api"),
			CaptureScriptConfigMap: envOr("CAPTURE_SCRIPT_CONFIGMAP", ""),
			WorkerMode:             envOr("WORKER_MODE", "simulate"),
			LMEKeySecret:           envOr("LME_PUBLIC_KEY_SECRET", ""),
		},
	}

	router := api.NewRouterWithRuns(db, coord)
	if err := http.ListenAndServe(":"+cfg.Port, router); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
