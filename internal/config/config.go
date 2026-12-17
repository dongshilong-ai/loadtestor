package config

import "os"

type Config struct {
	Port         string
	PgDSN        string
	CaptureDir   string
	StorageClass string
	WorkerImage  string
	ParserImage  string
}

func Load() (Config, error) {
	return Config{
		Port:         getenv("PORT", "8080"),
		PgDSN:        getenv("PG_DSN", ""),
		CaptureDir:   getenv("CAPTURE_DIR", "/captures"),
		StorageClass: getenv("STORAGE_CLASS", ""),
		WorkerImage:  getenv("WORKER_IMAGE", ""),
		ParserImage:  getenv("PARSER_IMAGE", ""),
	}, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
