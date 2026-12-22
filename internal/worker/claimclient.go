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

	"example.com/loadtest/internal/model"
)

type Slice struct {
	ID           int64      `json:"id"`
	RunID        string     `json:"run_id"`
	PlanID       string     `json:"plan_id"`
	Username     string     `json:"username"`
	Endpoint     string     `json:"endpoint"`
	Protocol     string     `json:"protocol"`
	MessageStart int64      `json:"message_start"`
	MessageCount int64      `json:"message_count"`
	Rate         float64    `json:"rate"`
	Seed         int64      `json:"seed"`
	Status       string     `json:"status"`
	ClaimedBy    string     `json:"claimed_by"`
	ClaimedAt    *time.Time `json:"claimed_at"`
	CompletedAt  *time.Time `json:"completed_at"`
	Attempts     int        `json:"attempts"`
}

type WorkerCred struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Endpoint     string `json:"endpoint"`
	Protocol     string `json:"protocol"`
	Password     string `json:"password"`
	SenderCompID string `json:"sender_comp_id"`
	TargetCompID string `json:"target_comp_id"`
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

func (c *ClaimClient) ClaimUser(ctx context.Context, protocol, workerID string) (*WorkerCred, error) {
	body, err := json.Marshal(map[string]string{"protocol": protocol, "worker_id": workerID, "run_id": c.RunID})
	if err != nil {
		return nil, fmt.Errorf("worker: encode claim user request: %w", err)
	}
	endpoint := c.baseURL() + "/api/v1/worker-users/claim"
	resp, err := c.do(ctx, endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("worker: claim user: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, responseError("claim user", resp)
	}

	var cred WorkerCred
	if err := json.NewDecoder(resp.Body).Decode(&cred); err != nil {
		return nil, fmt.Errorf("worker: decode claimed user: %w", err)
	}
	return &cred, nil
}

func (c *ClaimClient) ReleaseUser(ctx context.Context, userID, workerID string) error {
	body, err := json.Marshal(map[string]string{"worker_id": workerID})
	if err != nil {
		return fmt.Errorf("worker: encode release user request: %w", err)
	}
	endpoint := c.baseURL() + "/api/v1/worker-users/" + url.PathEscape(userID) + "/release"
	resp, err := c.do(ctx, endpoint, body)
	if err != nil {
		return fmt.Errorf("worker: release user %s: %w", userID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(fmt.Sprintf("release user %s", userID), resp)
	}
	return nil
}

func (c *ClaimClient) ReleaseSlice(ctx context.Context, runID string, sliceID int64, workerID string) error {
	body, err := json.Marshal(map[string]string{"worker_id": workerID})
	if err != nil {
		return fmt.Errorf("worker: encode release slice request: %w", err)
	}
	endpoint := c.baseURL() + "/api/v1/runs/" + url.PathEscape(runID) + "/slices/" +
		strconv.FormatInt(sliceID, 10) + "/release"
	resp, err := c.do(ctx, endpoint, body)
	if err != nil {
		return fmt.Errorf("worker: release slice %d: %w", sliceID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(fmt.Sprintf("release slice %d", sliceID), resp)
	}
	return nil
}

// GetMix loads a message mix for live rendering.
func (c *ClaimClient) GetMix(ctx context.Context, mixID string) (model.Mix, error) {
	var mix model.Mix
	endpoint := c.baseURL() + "/api/v1/mixes/" + url.PathEscape(mixID)
	if err := c.getJSON(ctx, endpoint, &mix, "get mix "+mixID); err != nil {
		return model.Mix{}, err
	}
	return mix, nil
}

// GetTemplate loads a single message template.
func (c *ClaimClient) GetTemplate(ctx context.Context, templateID string) (model.Template, error) {
	var tmpl model.Template
	endpoint := c.baseURL() + "/api/v1/templates/" + url.PathEscape(templateID)
	if err := c.getJSON(ctx, endpoint, &tmpl, "get template "+templateID); err != nil {
		return model.Template{}, err
	}
	return tmpl, nil
}

// ListRules loads the variation rules for a template.
func (c *ClaimClient) ListRules(ctx context.Context, templateID string) ([]model.Rule, error) {
	var rules []model.Rule
	endpoint := c.baseURL() + "/api/v1/templates/" + url.PathEscape(templateID) + "/rules"
	if err := c.getJSON(ctx, endpoint, &rules, "list rules "+templateID); err != nil {
		return nil, err
	}
	return rules, nil
}

func (c *ClaimClient) getJSON(ctx context.Context, endpoint string, out any, action string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("worker: %s: %w", action, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(action, resp)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("worker: %s: decode response: %w", action, err)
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
