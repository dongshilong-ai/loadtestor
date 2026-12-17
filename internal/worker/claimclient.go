package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Slice struct {
	ID           int64      `json:"id"`
	RunID        string     `json:"run_id"`
	PlanID       string     `json:"plan_id"`
	Username     string     `json:"username"`
	Endpoint     string     `json:"endpoint"`
	MessageStart int64      `json:"message_start"`
	MessageCount int64      `json:"message_count"`
	Rate         float64    `json:"rate"`
	Status       string     `json:"status"`
	ClaimedBy    string     `json:"claimed_by"`
	ClaimedAt    *time.Time `json:"claimed_at"`
	CompletedAt  *time.Time `json:"completed_at"`
	Attempts     int        `json:"attempts"`
}

type ClaimClient struct {
	BaseURL string
	RunID   string
	HTTP    *http.Client
}

func (c *ClaimClient) Claim(ctx context.Context, workerID string) (*Slice, error) {
	body, err := json.Marshal(map[string]string{"worker_id": workerID})
	if err != nil {
		return nil, fmt.Errorf("worker: encode claim request: %w", err)
	}
	endpoint := c.baseURL() + "/api/v1/runs/" + url.PathEscape(c.RunID) + "/slices/claim"
	resp, err := c.do(ctx, endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("worker: claim slice: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, responseError("claim slice", resp)
	}

	var slice Slice
	if err := json.NewDecoder(resp.Body).Decode(&slice); err != nil {
		return nil, fmt.Errorf("worker: decode claimed slice: %w", err)
	}
	return &slice, nil
}

func (c *ClaimClient) Complete(ctx context.Context, sliceID int64, status string) error {
	body, err := json.Marshal(map[string]string{"status": status})
	if err != nil {
		return fmt.Errorf("worker: encode complete request: %w", err)
	}
	endpoint := c.baseURL() + "/api/v1/runs/" + url.PathEscape(c.RunID) + "/slices/" +
		strconv.FormatInt(sliceID, 10) + "/complete"
	resp, err := c.do(ctx, endpoint, body)
	if err != nil {
		return fmt.Errorf("worker: complete slice %d: %w", sliceID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(fmt.Sprintf("complete slice %d", sliceID), resp)
	}
	return nil
}

func (c *ClaimClient) baseURL() string {
	return strings.TrimRight(c.BaseURL, "/")
}

func (c *ClaimClient) do(ctx context.Context, endpoint string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	return client.Do(req)
}

func responseError(action string, resp *http.Response) error {
	detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	msg := strings.TrimSpace(string(detail))
	if msg == "" {
		return fmt.Errorf("worker: %s: unexpected status %d", action, resp.StatusCode)
	}
	return fmt.Errorf("worker: %s: unexpected status %d: %s", action, resp.StatusCode, msg)
}
