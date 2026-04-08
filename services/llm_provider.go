package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/sj221097/llm-gateway/models"
)

type LLMProvider interface {
	Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error)
	Embeddings(ctx context.Context, req models.EmbeddingRequest) (*models.EmbeddingResponse, error)
	Name() string
}

type OpenAIProvider struct {
	apiKey string
	client *http.Client
}

func NewOpenAIProvider(apiKey string) *OpenAIProvider {
	return &OpenAIProvider{
		apiKey: apiKey,
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

func (p *OpenAIProvider) Name() string { return "openai" }

func (p *OpenAIProvider) Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	payload := map[string]interface{}{
		"model":      req.Model,
		"messages":   req.Messages,
		"stream":     false,
	}

	if req.Temperature > 0 {
		payload["temperature"] = req.Temperature
	}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}

	body, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openai error: %s", string(respBody))
	}

	var openaiResp struct {
		ID                string `json:"id"`
		Object            string `json:"object"`
		Created           int64  `json:"created"`
		Model             string `json:"model"`
		SystemFingerprint string `json:"system_fingerprint,omitempty"`
		Choices           []struct {
			Index        int `json:"index"`
			Message      struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}

	if err := json.Unmarshal(respBody, &openaiResp); err != nil {
		return nil, fmt.Errorf("unmarshal error: %w, body: %s", err, string(respBody))
	}

	choices := make([]models.Choice, len(openaiResp.Choices))
	for i, c := range openaiResp.Choices {
		choices[i] = models.Choice{
			Index: c.Index,
			Message: models.ChatMessage{
				Role:    c.Message.Role,
				Content: c.Message.Content,
			},
			FinishReason: c.FinishReason,
		}
	}

	return &models.ChatResponse{
		ID:                openaiResp.ID,
		Object:            openaiResp.Object,
		Created:           openaiResp.Created,
		Model:             openaiResp.Model,
		Provider:          "openai",
		SystemFingerprint: openaiResp.SystemFingerprint,
		Choices:           choices,
		Usage: models.Usage{
			PromptTokens:     openaiResp.Usage.PromptTokens,
			CompletionTokens: openaiResp.Usage.CompletionTokens,
			TotalTokens:      openaiResp.Usage.TotalTokens,
		},
	}, nil
}

func (p *OpenAIProvider) Embeddings(ctx context.Context, req models.EmbeddingRequest) (*models.EmbeddingResponse, error) {
	payload := map[string]interface{}{
		"model": req.Model,
		"input": req.Input,
	}
	if req.EncodingFormat != "" {
		payload["encoding_format"] = req.EncodingFormat
	} else {
		payload["encoding_format"] = "float"
	}

	body, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openai embeddings error: %s", string(respBody))
	}

	var embResp struct {
		Object string `json:"object"`
		Data   []struct {
			Object    string    `json:"object"`
			Embedding []float64 `json:"embedding"`
			Index     int       `json:"index"`
		} `json:"data"`
		Model string `json:"model"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBody, &embResp); err != nil {
		return nil, err
	}

	embeddings := make([]models.Embedding, len(embResp.Data))
	for i, d := range embResp.Data {
		embeddings[i] = models.Embedding{
			Object:    d.Object,
			Embedding: d.Embedding,
			Index:     d.Index,
		}
	}

	return &models.EmbeddingResponse{
		Object:   embResp.Object,
		Data:     embeddings,
		Model:    embResp.Model,
		Provider: "openai",
		Usage: models.Usage{
			PromptTokens:     embResp.Usage.PromptTokens,
			CompletionTokens: embResp.Usage.CompletionTokens,
			TotalTokens:      embResp.Usage.TotalTokens,
		},
	}, nil
}

type AnthropicProvider struct {
	apiKey string
	client *http.Client
}

func NewAnthropicProvider(apiKey string) *AnthropicProvider {
	return &AnthropicProvider{
		apiKey: apiKey,
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

func (p *AnthropicProvider) Name() string { return "anthropic" }

func (p *AnthropicProvider) Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	system := ""
	var messages []map[string]string
	for _, m := range req.Messages {
		if m.Role == "system" {
			system = m.Content
		} else {
			messages = append(messages, map[string]string{
				"role": m.Role, "content": m.Content,
			})
		}
	}

	payload := map[string]interface{}{
		"model":       req.Model,
		"messages":    messages,
		"max_tokens":  req.MaxTokens,
	}

	if req.Temperature > 0 {
		payload["temperature"] = req.Temperature
	}
	if system != "" {
		payload["system"] = system
	}

	body, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	httpReq.Header.Set("anthropic-dangerous-direct-browser-access", "true")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("anthropic error: %s", string(respBody))
	}

	var anthropicResp struct {
		ID           string `json:"id"`
		Type         string `json:"type"`
		Role         string `json:"role"`
		Content      []struct {
			Type string `json:"type"`
			Text string `json:"text,omitempty"`
		} `json:"content"`
		Model      string `json:"model"`
		StopReason string `json:"stop_reason"`
		StopSeq    string `json:"stop_sequence"`
		Usage      struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBody, &anthropicResp); err != nil {
		return nil, fmt.Errorf("unmarshal anthropic: %w", err)
	}

	content := ""
	for _, c := range anthropicResp.Content {
		if c.Type == "text" {
			content += c.Text
		}
	}

	return &models.ChatResponse{
		ID:     anthropicResp.ID,
		Object: "chat.completion",
		Created: time.Now().Unix(),
		Model:   anthropicResp.Model,
		Provider: "anthropic",
		Choices: []models.Choice{
			{
				Index: 0,
				Message: models.ChatMessage{
					Role:    "assistant",
					Content: content,
				},
				FinishReason: anthropicResp.StopReason,
			},
		},
		Usage: models.Usage{
			PromptTokens:     anthropicResp.Usage.InputTokens,
			CompletionTokens: anthropicResp.Usage.OutputTokens,
			TotalTokens:      anthropicResp.Usage.InputTokens + anthropicResp.Usage.OutputTokens,
		},
	}, nil
}

func (p *AnthropicProvider) Embeddings(ctx context.Context, req models.EmbeddingRequest) (*models.EmbeddingResponse, error) {
	return nil, fmt.Errorf("anthropic does not support embeddings API")
}

type ProviderRouter struct {
	openai    *OpenAIProvider
	anthropic *AnthropicProvider
	routing   map[string]string
}

func NewProviderRouter(openAIKey, anthropicKey string, routing map[string]string) *ProviderRouter {
	var openai *OpenAIProvider
	var anthropic *AnthropicProvider

	if openAIKey != "" {
		openai = NewOpenAIProvider(openAIKey)
	}
	if anthropicKey != "" {
		anthropic = NewAnthropicProvider(anthropicKey)
	}

	return &ProviderRouter{
		openai:    openai,
		anthropic: anthropic,
		routing:   routing,
	}
}

func (r *ProviderRouter) Route(model string) (LLMProvider, string, error) {
	// Check if model is prefixed with provider
	if strings.HasPrefix(model, "openai/") {
		model = strings.TrimPrefix(model, "openai/")
		if r.openai != nil {
			return r.openai, model, nil
		}
		return nil, "", fmt.Errorf("openai provider not configured")
	}
	if strings.HasPrefix(model, "anthropic/") {
		model = strings.TrimPrefix(model, "anthropic/")
		if r.anthropic != nil {
			return r.anthropic, model, nil
		}
		return nil, "", fmt.Errorf("anthropic provider not configured")
	}

	// Check routing table
	if target, ok := r.routing[model]; ok {
		model = target
	}

	// Default routing: prefer openai
	if r.openai != nil {
		return r.openai, model, nil
	}
	if r.anthropic != nil {
		return r.anthropic, model, nil
	}

	return nil, "", fmt.Errorf("no LLM provider configured")
}

func (r *ProviderRouter) Health() map[string]string {
	status := make(map[string]string)
	if r.openai != nil {
		status["openai"] = "configured"
	} else {
		status["openai"] = "not_configured"
	}
	if r.anthropic != nil {
		status["anthropic"] = "configured"
	} else {
		status["anthropic"] = "not_configured"
	}
	return status
}
