package planner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/example/aliexpress-wishlist/api/internal/contracts"
)

type Client interface {
	Plan(context.Context, []string, int) ([]contracts.TopicPlan, error)
	Probe(context.Context) error
}

type HTTPClient struct {
	baseURL string
	client  *http.Client
}

func NewHTTPClient(baseURL string, timeout time.Duration) *HTTPClient {
	return &HTTPClient{baseURL: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: timeout}}
}

func (c *HTTPClient) Plan(ctx context.Context, topics []string, count int) ([]contracts.TopicPlan, error) {
	payload, _ := json.Marshal(map[string]any{"topics": topics, "essentials_per_topic": count})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/plan", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var body struct {
			Detail struct {
				Message string `json:"message"`
			} `json:"detail"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		if body.Detail.Message == "" {
			body.Detail.Message = resp.Status
		}
		return nil, fmt.Errorf("planner: %s", body.Detail.Message)
	}
	var body struct {
		Plans []struct {
			Topic      string `json:"topic"`
			Essentials []struct {
				Name        string `json:"name"`
				SearchQuery string `json:"search_query"`
				Reason      string `json:"reason"`
				Priority    int    `json:"priority"`
			} `json:"essentials"`
		} `json:"plans"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	plans := make([]contracts.TopicPlan, 0, len(body.Plans))
	for topicIndex, plan := range body.Plans {
		essentials := make([]contracts.EssentialItem, 0, len(plan.Essentials))
		for itemIndex, item := range plan.Essentials {
			essentials = append(essentials, contracts.EssentialItem{
				ID: fmt.Sprintf("t%d-e%d", topicIndex+1, itemIndex+1), Name: item.Name,
				SearchQuery: item.SearchQuery, Reason: item.Reason, Priority: item.Priority,
			})
		}
		plans = append(plans, contracts.TopicPlan{Topic: plan.Topic, Essentials: essentials})
	}
	return plans, nil
}

func (c *HTTPClient) Probe(ctx context.Context) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/readyz", nil)
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("planner is not ready")
	}
	return nil
}
