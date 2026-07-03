package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

type openAIClient struct {
	apiKey string
	model  string
	http   *http.Client
}

func newOpenAIClient() *openAIClient {
	return &openAIClient{
		apiKey: os.Getenv("OPENAI_API_KEY"),
		model:  getenv("OPENAI_MODEL", "gpt-4o-mini"),
		http:   &http.Client{Timeout: 30 * time.Second},
	}
}

// PaywallVariant is one auto-generated paywall version: a headline, body
// copy, CTA text, and a short rationale so a human can sanity-check why the
// model wrote what it wrote before it goes live.
type PaywallVariant struct {
	Key       string `json:"key"`
	Headline  string `json:"headline"`
	Body      string `json:"body"`
	CTAText   string `json:"cta_text"`
	Rationale string `json:"rationale"`
}

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
	Temperature    float64         `json:"temperature"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

type generatedSet struct {
	Variants []PaywallVariant `json:"variants"`
}

// GenerateVariants asks the model for `count` distinct paywall copy
// variants for the given product, each with a different pricing psychology
// angle (urgency, value-framing, social proof, etc.) so the experiment has
// meaningfully different arms rather than reworded duplicates.
func (c *openAIClient) GenerateVariants(ctx context.Context, productDescription string, count int) ([]PaywallVariant, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY is not set")
	}

	prompt := fmt.Sprintf(`You are a subscription pricing copywriter. Product: %s

Generate exactly %d distinct paywall variants for an A/B test. Each variant
should use a genuinely different conversion angle (e.g. urgency/scarcity,
value-per-day framing, social proof, feature-benefit led, risk-reversal).
Keep headline under 8 words, body under 30 words, CTA under 5 words.

Respond with JSON matching this shape exactly:
{"variants": [{"key": "variant_a", "headline": "...", "body": "...", "cta_text": "...", "rationale": "..."}]}`,
		productDescription, count)

	reqBody := chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: "You write high-converting SaaS paywall copy and always respond with strict JSON."},
			{Role: "user", Content: prompt},
		},
		ResponseFormat: &responseFormat{Type: "json_object"},
		Temperature:    0.9,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.openai.com/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openai returned status %d", resp.StatusCode)
	}

	var cr chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&cr); err != nil {
		return nil, fmt.Errorf("decode openai response: %w", err)
	}
	if len(cr.Choices) == 0 {
		return nil, fmt.Errorf("openai returned no choices")
	}

	var gs generatedSet
	if err := json.Unmarshal([]byte(cr.Choices[0].Message.Content), &gs); err != nil {
		return nil, fmt.Errorf("parse variant JSON: %w", err)
	}

	return gs.Variants, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
