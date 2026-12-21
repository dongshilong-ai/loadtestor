package config

import (
	"os"
	"strings"
)

type Config struct {
	Port         string
	PgDSN        string
	CaptureDir   string
	StorageClass string
	WorkerImage  string
	ParserImage  string
	SeedDefaults bool
}

func Load() (Config, error) {
	return Config{
		Port:         getenv("PORT", "8080"),
		PgDSN:        getenv("PG_DSN", ""),
		CaptureDir:   getenv("CAPTURE_DIR", "/captures"),
		StorageClass: getenv("STORAGE_CLASS", ""),
		WorkerImage:  getenv("WORKER_IMAGE", ""),
		ParserImage:  getenv("PARSER_IMAGE", ""),
		SeedDefaults: seedDefaults(),
	}, nil
}

// seedDefaults reports whether the built-in messages should be installed on
// startup. It defaults to true and can be disabled with SEED_DEFAULTS=false.
func seedDefaults() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("SEED_DEFAULTS"))) {
	case "false", "0", "no", "off":
		return false
	default:
		return true
	}
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
