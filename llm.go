package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Claude is a minimal client for the Anthropic Messages API.
type Claude struct {
	APIKey  string
	Model   string
	BaseURL string
	HTTP    *http.Client
}

// NewClaude returns a client, or nil when ANTHROPIC_API_KEY is not set (offline mode).
func NewClaude() *Claude {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		return nil
	}
	model := os.Getenv("PP_MODEL")
	if model == "" {
		model = "claude-sonnet-5-5"
	}
	return &Claude{APIKey: key, Model: model, BaseURL: "https://api.anthropic.com", HTTP: &http.Client{Timeout: 120 * time.Second}}
}

// Ask sends one system prompt and one user message and returns the text reply.
func (c *Claude) Ask(system, user string, maxTokens int) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"model":      c.Model,
		"max_tokens": maxTokens,
		"system":     system,
		"messages":   []map[string]string{{"role": "user", "content": user}},
	})
	req, _ := http.NewRequest("POST", c.BaseURL+"/v1/messages", bytes.NewReader(body))
	req.Header.Set("x-api-key", c.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("claude api %d: %s", resp.StatusCode, string(raw))
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	return b.String(), nil
}

// extractJSON pulls the first JSON object out of a model reply.
func extractJSON(s string) string {
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start < 0 || end <= start {
		return ""
	}
	return s[start : end+1]
}
