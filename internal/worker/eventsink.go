package worker

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// HTTPEventSink returns a Sink that POSTs {shard_id, level, message} to
// <baseURL>/api/v1/runs/<runID>/events. Best-effort: errors are ignored so the
// driver is never blocked by event reporting. Uses a short client timeout.
func HTTPEventSink(baseURL, runID string, shardID int) func(level, msg string) {
	url := strings.TrimRight(baseURL, "/") + "/api/v1/runs/" + runID + "/events"
	client := &http.Client{Timeout: 2 * time.Second}
	return func(level, msg string) {
		body, err := json.Marshal(struct {
			ShardID int    `json:"shard_id"`
			Level   string `json:"level"`
			Message string `json:"message"`
		}{ShardID: shardID, Level: level, Message: msg})
		if err != nil {
			return
		}
		req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
}
