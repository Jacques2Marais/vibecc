package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

const defaultCerebrasURL = "https://api.cerebras.ai/v1"

// Cerebras implements the Provider interface for Cerebras Inference
// Cerebras uses an OpenAI-compatible API
type Cerebras struct {
	model   string
	apiKey  string
	baseURL string
	client  *http.Client
}

// NewCerebras creates a new Cerebras provider
// Production models (Dec 2025):
//   - llama-3.3-70b (~2100 tok/s)
//   - llama3.1-8b (~2200 tok/s)
//   - qwen-3-32b (~2600 tok/s)
//   - gpt-oss-120b (~3000 tok/s)
// Preview models:
//   - qwen-3-235b-a22b-instruct-2507
//   - zai-glm-4.6 (reasoning model)
func NewCerebras(model string, apiKey string, baseURL string) *Cerebras {
	if baseURL == "" {
		baseURL = defaultCerebrasURL
	}
	if model == "" {
		model = "llama-3.3-70b" // Good balance of speed and capability
	}
	return &Cerebras{
		model:   model,
		apiKey:  apiKey,
		baseURL: baseURL,
		client:  &http.Client{},
	}
}

func (c *Cerebras) Name() string {
	return "cerebras"
}

// Cerebras uses OpenAI-compatible request/response format
type cerebrasRequest struct {
	Model    string            `json:"model"`
	Messages []cerebrasMessage `json:"messages"`
	Stream   bool              `json:"stream,omitempty"`
}

type cerebrasMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type cerebrasResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func (c *Cerebras) Chat(ctx context.Context, messages []Message) (*Response, error) {
	// Convert messages to Cerebras format (OpenAI-compatible)
	cbrMessages := make([]cerebrasMessage, len(messages))
	for i, m := range messages {
		cbrMessages[i] = cerebrasMessage{
			Role:    m.Role,
			Content: m.Content,
		}
	}

	reqBody := cerebrasRequest{
		Model:    c.model,
		Messages: cbrMessages,
		Stream:   false,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var cbrResp cerebrasResponse
	if err := json.Unmarshal(respBody, &cbrResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if cbrResp.Error != nil {
		return nil, fmt.Errorf("Cerebras API error: %s", cbrResp.Error.Message)
	}

	if len(cbrResp.Choices) == 0 {
		return nil, fmt.Errorf("no response choices returned")
	}

	return &Response{
		Content: cbrResp.Choices[0].Message.Content,
		Usage: Usage{
			PromptTokens:     cbrResp.Usage.PromptTokens,
			CompletionTokens: cbrResp.Usage.CompletionTokens,
			TotalTokens:      cbrResp.Usage.TotalTokens,
		},
	}, nil
}

func (c *Cerebras) ChatWithSystem(ctx context.Context, systemPrompt string, userMessage string) (*Response, error) {
	messages := []Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userMessage},
	}
	return c.Chat(ctx, messages)
}
