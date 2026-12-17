package worker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"example.com/loadtest/internal/model"
)

func writeShardsFile(t *testing.T, shards []model.Shard) string {
	t.Helper()
	data, err := json.Marshal(shards)
	if err != nil {
		t.Fatalf("marshal shards: %v", err)
	}
	path := filepath.Join(t.TempDir(), "shards.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write shards: %v", err)
	}
	return path
}

func TestLoadShardFromFileSelectsCompletionIndex(t *testing.T) {
	shards := []model.Shard{
		{RunID: "run", ID: 0, StartIndex: 0, Count: 10, Rate: 1, Seed: 7},
		{RunID: "run", ID: 1, StartIndex: 10, Count: 10, Rate: 1, Seed: 8},
		{RunID: "run", ID: 2, StartIndex: 20, Count: 10, Rate: 1, Seed: 9},
	}
	path := writeShardsFile(t, shards)

	got, err := LoadShard(path, 1)
	if err != nil {
		t.Fatalf("LoadShard error: %v", err)
	}
	if !reflect.DeepEqual(got, shards[1]) {
		t.Errorf("shard = %#v, want %#v", got, shards[1])
	}
}

func TestLoadShardFromFileRejectsOutOfRangeIndex(t *testing.T) {
	shards := []model.Shard{
		{RunID: "run", ID: 0, StartIndex: 0, Count: 10},
		{RunID: "run", ID: 1, StartIndex: 10, Count: 10},
	}
	path := writeShardsFile(t, shards)

	for _, idx := range []int{-1, 2} {
		if _, err := LoadShard(path, idx); err == nil {
			t.Errorf("LoadShard(index=%d) = nil error, want out-of-range error", idx)
		}
	}
}

func TestLoadShardInlineSingleShard(t *testing.T) {
	want := model.Shard{RunID: "dev", ID: 4, StartIndex: 40, Count: 5, Rate: 2.5, Seed: 11}
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("marshal shard: %v", err)
	}

	got, err := LoadShard(string(raw), 0)
	if err != nil {
		t.Fatalf("LoadShard error: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("shard = %#v, want %#v", got, want)
	}
}

func TestLoadShardEmptyValue(t *testing.T) {
	if _, err := LoadShard("", 0); err == nil {
		t.Error("LoadShard(\"\") = nil error, want error")
	}
}
