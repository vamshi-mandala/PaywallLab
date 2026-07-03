package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// fliptClient talks to a running Flipt instance's variant evaluation endpoint.
// Flipt's REST evaluation API has moved around across versions (v1 -> ofrep),
// so double check the exact path/payload against the Flipt version you deploy:
// https://www.flipt.io/docs/reference/evaluation/variant-evaluation
type fliptClient struct {
	baseURL string
	http    *http.Client
}

func newFliptClient(baseURL string) *fliptClient {
	return &fliptClient{
		baseURL: baseURL,
		http:    &http.Client{Timeout: 3 * time.Second},
	}
}

type variantEvalRequest struct {
	FlagKey  string            `json:"flagKey"`
	EntityID string            `json:"entityId"`
	Context  map[string]string `json:"context,omitempty"`
}

type variantEvalResponse struct {
	FlagKey       string `json:"flagKey"`
	VariantKey    string `json:"variantKey"`
	VariantAttach string `json:"variantAttachment"`
	Match         bool   `json:"match"`
	Reason        string `json:"reason"`
}

// EvaluateVariant asks Flipt which variant this entity should see for a flag,
// then returns it so the caller can serve it and log the assignment.
func (c *fliptClient) EvaluateVariant(namespace, flagKey, entityID string, evalContext map[string]string) (*variantEvalResponse, error) {
	body, err := json.Marshal(variantEvalRequest{
		FlagKey:  flagKey,
		EntityID: entityID,
		Context:  evalContext,
	})
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/api/v1/namespaces/%s/evaluate/variant", c.baseURL, namespace)
	resp, err := c.http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("flipt request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("flipt returned status %d", resp.StatusCode)
	}

	var out variantEvalResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode flipt response: %w", err)
	}
	return &out, nil
}
