package llm

import (
	"context"
	"fmt"
)

// Message represents a chat message
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Response represents an LLM response
type Response struct {
	Content string
	Usage   Usage
}

// Usage represents token usage information
type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// Provider defines the interface for LLM providers
type Provider interface {
	// Name returns the provider name
	Name() string
	
	// Chat sends a chat completion request
	Chat(ctx context.Context, messages []Message) (*Response, error)
	
	// ChatWithSystem sends a chat request with a system prompt
	ChatWithSystem(ctx context.Context, systemPrompt string, userMessage string) (*Response, error)
}

// NewProvider creates a new LLM provider based on the provider name
func NewProvider(providerName string, model string, apiKey string, baseURL string) (Provider, error) {
	switch providerName {
	case "openai":
		return NewOpenAI(model, apiKey, baseURL), nil
	case "anthropic":
		return NewAnthropic(model, apiKey, baseURL), nil
	case "gemini", "google":
		return NewGemini(model, apiKey, baseURL), nil
	case "cerebras":
		return NewCerebras(model, apiKey, baseURL), nil
	case "ollama":
		return NewOllama(model, baseURL), nil
	default:
		return nil, fmt.Errorf("unknown provider: %s", providerName)
	}
}
