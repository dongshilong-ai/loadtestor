package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("PG_DSN", "")
	t.Setenv("CAPTURE_DIR", "")
	t.Setenv("STORAGE_CLASS", "")
	t.Setenv("WORKER_IMAGE", "")
	t.Setenv("PARSER_IMAGE", "")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	want := Config{
		Port:         "8080",
		PgDSN:        "",
		CaptureDir:   "/captures",
		StorageClass: "",
		WorkerImage:  "",
		ParserImage:  "",
	}
	if got != want {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("PG_DSN", "postgres://x")
	t.Setenv("CAPTURE_DIR", "/data")
	t.Setenv("STORAGE_CLASS", "rwx")
	t.Setenv("WORKER_IMAGE", "w:1")
	t.Setenv("PARSER_IMAGE", "p:1")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	want := Config{
		Port:         "9090",
		PgDSN:        "postgres://x",
		CaptureDir:   "/data",
		StorageClass: "rwx",
		WorkerImage:  "w:1",
		ParserImage:  "p:1",
	}
	if got != want {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}
}
