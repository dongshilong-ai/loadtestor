package main

import (
	"context"
	"log"
	"net/http"

	"example.com/loadtest/internal/api"
	"example.com/loadtest/internal/config"
	"example.com/loadtest/internal/store"
)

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

	router := api.NewRouter(db)
	if err := http.ListenAndServe(":"+cfg.Port, router); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
