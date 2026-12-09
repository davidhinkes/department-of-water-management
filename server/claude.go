package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"testing"
	"time"

	"github.com/davidhinkes/department-of-water-management/server/game"
)

// claudeAI calls the Claude Messages API with one forced tool, and returns the tool input.
type claudeAI struct {
	key, baseURL string
	models       map[string]string
	client       *http.Client
	limit        func() error
}

func (c *claudeAI) Call(ctx context.Context, r game.Request) (json.RawMessage, error) {
	// Tripwire: tests must never spend real tokens. Inside `go test` this refuses every call,
	// whatever the environment holds.
	if testing.Testing() {
		return nil, fmt.Errorf("real Claude call attempted during tests (%s)", r.Role)
	}
	if err := c.limit(); err != nil {
		return nil, err
	}
	model := c.models[r.Tier]
	if model == "" {
		model = c.models["quick"]
	}
	maxTokens := r.Max
	if maxTokens <= 0 {
		maxTokens = 1024
	}
	body := map[string]any{
		"model":       model,
		"max_tokens":  maxTokens,
		"system":      []map[string]any{{"type": "text", "text": r.System, "cache_control": map[string]string{"type": "ephemeral"}}},
		"messages":    []map[string]any{{"role": "user", "content": r.Prompt}},
		"tools":       []map[string]any{{"name": r.Tool, "description": "Give your answer by calling this tool.", "input_schema": r.Schema}},
		"tool_choice": map[string]any{"type": "tool", "name": r.Tool},
		// A forced tool call can't think first, and thinking would eat the budget anyway (L7 in Mens Rea).
		"thinking": map[string]string{"type": "disabled"},
	}
	buf, _ := json.Marshal(body)
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		start := time.Now()
		req, _ := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/v1/messages", bytes.NewReader(buf))
		req.Header.Set("content-type", "application/json")
		req.Header.Set("x-api-key", c.key)
		req.Header.Set("anthropic-version", "2023-06-01")
		resp, err := c.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		log.Printf("claude %s %s: %d in %v, %d bytes", r.Role, model, resp.StatusCode, time.Since(start).Round(time.Millisecond), len(b))
		if resp.StatusCode == 429 || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("claude %d: %s", resp.StatusCode, b)
			time.Sleep(time.Second)
			continue
		}
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("claude %d: %s", resp.StatusCode, b)
		}
		var out struct {
			Content []struct {
				Type  string          `json:"type"`
				Name  string          `json:"name"`
				Input json.RawMessage `json:"input"`
			} `json:"content"`
			StopReason string `json:"stop_reason"`
		}
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, err
		}
		for _, blk := range out.Content {
			if blk.Type == "tool_use" && blk.Name == r.Tool {
				return blk.Input, nil
			}
		}
		lastErr = fmt.Errorf("claude: no tool call (stop_reason %s)", out.StopReason)
	}
	return nil, lastErr
}
