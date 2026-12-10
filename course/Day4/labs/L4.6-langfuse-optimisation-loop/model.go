package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Chatter is one model call: a system message and a user message in, text out.
type Chatter interface {
	Chat(ctx context.Context, system, user string) (string, error)
}

var ErrBudget = errors.New("model-call budget exhausted")

// Budget is the hard cap on model calls. Every attempt counts, retries included.
type Budget struct{ Max, Used int }

type Capped struct {
	Inner  Chatter
	Budget *Budget
}

func (c Capped) Chat(ctx context.Context, system, user string) (string, error) {
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		if c.Budget.Used >= c.Budget.Max {
			return "", ErrBudget
		}
		c.Budget.Used++
		var out string
		if out, err = c.Inner.Chat(ctx, system, user); err == nil {
			return out, nil
		}
		if ctx.Err() != nil {
			break
		}
	}
	return "", err
}

// Gateway talks to the Platform's model gateway (OpenAI-compatible). The
// gateway adds the provider key; this client sends none.
type Gateway struct {
	URL, Model string
	HTTP       *http.Client
}

func NewGateway(url, model string) *Gateway {
	return &Gateway{URL: strings.TrimRight(url, "/"), Model: model, HTTP: &http.Client{Timeout: 120 * time.Second}}
}

func (g *Gateway) Chat(ctx context.Context, system, user string) (string, error) {
	payload := map[string]any{
		"model": g.Model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		// gpt-oss spends tokens on reasoning before it answers; a small cap leaves the content empty.
		"max_tokens": 3000,
	}
	// Current Claude models answer HTTP 400 "`temperature` is deprecated for this model".
	if !strings.HasPrefix(g.Model, "claude-") {
		payload["temperature"] = 0
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, g.URL+"/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("gateway answered HTTP %d", resp.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return "", errors.New("gateway reply has no choices")
	}
	return out.Choices[0].Message.Content, nil
}
