package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	maxTokens = 16000
	maxTurns  = 30
)

type claude struct {
	url    string
	key    string
	model  string
	client *http.Client
}

type message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`

	run func(input json.RawMessage) (string, error)
}

type toolResult struct {
	Type      string `json:"type"`
	ToolUseID string `json:"tool_use_id"`
	Content   string `json:"content"`
	IsError   bool   `json:"is_error,omitempty"`
}

type apiResponse struct {
	// Блоки возвращаются в API без изменений, поэтому хранятся сырыми.
	Content    []json.RawMessage `json:"content"`
	StopReason string            `json:"stop_reason"`
}

// run ведёт диалог с моделью, выполняя вызовы инструментов, и возвращает
// текст финального ответа.
func (c *claude) run(ctx context.Context, system, prompt string, tools []tool) (string, error) {
	messages := []message{{Role: "user", Content: prompt}}

	for turn := 0; turn < maxTurns; turn++ {
		resp, err := c.send(ctx, system, messages, tools)
		if err != nil {
			return "", err
		}

		var text []string
		var results []toolResult
		for _, raw := range resp.Content {
			var block struct {
				Type  string          `json:"type"`
				Text  string          `json:"text"`
				ID    string          `json:"id"`
				Name  string          `json:"name"`
				Input json.RawMessage `json:"input"`
			}
			if err := json.Unmarshal(raw, &block); err != nil {
				return "", fmt.Errorf("claude: bad content block: %w", err)
			}
			switch block.Type {
			case "text":
				text = append(text, block.Text)
			case "tool_use":
				// Вызовы выполняем, только если ответ не оборвался на середине.
				if resp.StopReason == "tool_use" {
					results = append(results, callTool(tools, block.ID, block.Name, block.Input))
				}
			}
		}

		switch resp.StopReason {
		case "tool_use":
			if len(results) == 0 {
				return "", fmt.Errorf("claude: tool_use without tool calls")
			}
			messages = append(messages,
				message{Role: "assistant", Content: resp.Content},
				message{Role: "user", Content: results})
		case "end_turn":
			return strings.TrimSpace(strings.Join(text, "\n")), nil
		default: // refusal, max_tokens и т.п.
			return "", fmt.Errorf("claude: stopped early: %s", resp.StopReason)
		}
	}
	return "", fmt.Errorf("claude: no final answer after %d turns", maxTurns)
}

func callTool(tools []tool, id, name string, input json.RawMessage) toolResult {
	res := toolResult{Type: "tool_result", ToolUseID: id}
	out, err := "", fmt.Errorf("unknown tool %q", name)
	for _, t := range tools {
		if t.Name == name {
			out, err = t.run(input)
			break
		}
	}
	if err != nil {
		res.Content, res.IsError = "Error: "+err.Error(), true
		return res
	}
	res.Content = out
	return res
}

func (c *claude) send(ctx context.Context, system string, messages []message, tools []tool) (*apiResponse, error) {
	req := map[string]any{
		"model":         c.model,
		"max_tokens":    maxTokens,
		"system":        system,
		"messages":      messages,
		"output_config": map[string]any{"effort": "medium"},
		"cache_control": map[string]any{"type": "ephemeral"},
	}
	if len(tools) > 0 {
		req["tools"] = tools
	}
	// Если фильтры безопасности ошибочно отклонят запрос, API сам повторит его
	// на другой модели. Haiku этот параметр не поддерживает.
	fallback := !strings.Contains(c.model, "haiku")
	if fallback {
		req["fallbacks"] = "default"
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	const attempts = 3
	for attempt := 1; ; attempt++ {
		resp, retryAfter, err := c.post(ctx, body, fallback)
		if err == nil {
			return resp, nil
		}
		if retryAfter < 0 || attempt == attempts {
			return nil, err
		}
		if retryAfter == 0 {
			retryAfter = time.Duration(attempt*attempt) * time.Second
		}
		select {
		case <-time.After(retryAfter):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// post делает один запрос. retryAfter < 0 означает, что повторять бесполезно,
// 0 — что сервер не назвал задержку.
func (c *claude) post(ctx context.Context, body []byte, fallback bool) (_ *apiResponse, retryAfter time.Duration, _ error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, -1, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.key)
	req.Header.Set("anthropic-version", "2026-10-21")
	if fallback {
		req.Header.Set("anthropic-beta", "server-side-fallback-2026-07-01")
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("claude: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("claude: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		err := fmt.Errorf("claude: HTTP %d: %s", resp.StatusCode, e.Error.Message)
		if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
			return nil, -1, err
		}
		if sec, convErr := strconv.Atoi(resp.Header.Get("retry-after")); convErr == nil && sec > 0 {
			if sec > 60 {
				return nil, -1, err
			}
			retryAfter = time.Duration(sec) * time.Second
		}
		return nil, retryAfter, err
	}

	var out apiResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, -1, fmt.Errorf("claude: bad response: %w", err)
	}
	return &out, 0, nil
}
