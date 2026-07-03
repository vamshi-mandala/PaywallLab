package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// fliptAdminClient creates/updates flags and variants via Flipt's admin
// REST API. Confirm exact paths against your Flipt version:
// https://www.flipt.io/docs/reference/rest/flags
type fliptAdminClient struct {
	baseURL string
	http    *http.Client
}

func newFliptAdminClient(baseURL string) *fliptAdminClient {
	return &fliptAdminClient{
		baseURL: baseURL,
		http:    &http.Client{Timeout: 5 * time.Second},
	}
}

const namespace = "default"

func (c *fliptAdminClient) EnsureFlag(ctx context.Context, key, name string) error {
	body, _ := json.Marshal(map[string]any{
		"key":     key,
		"name":    name,
		"type":    "VARIANT_FLAG_TYPE",
		"enabled": true,
	})
	url := fmt.Sprintf("%s/api/v1/namespaces/%s/flags", c.baseURL, namespace)
	return c.post(ctx, url, body)
}

func (c *fliptAdminClient) CreateVariant(ctx context.Context, flagKey string, v PaywallVariant) error {
	attachment, _ := json.Marshal(map[string]string{
		"headline": v.Headline,
		"body":     v.Body,
		"cta_text": v.CTAText,
	})

	body, _ := json.Marshal(map[string]any{
		"key":        v.Key,
		"attachment": string(attachment),
	})
	url := fmt.Sprintf("%s/api/v1/namespaces/%s/flags/%s/variants", c.baseURL, namespace, flagKey)
	return c.post(ctx, url, body)
}

func (c *fliptAdminClient) post(ctx context.Context, url string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("flipt admin request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("flipt admin returned status %d for %s", resp.StatusCode, url)
	}
	return nil
}
