package models

import (
	"time"

	"github.com/google/uuid"
)

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Name    string `json:"name,omitempty"`
}

type ChatRequest struct {
	Model       string          `json:"model"`
	Messages    []ChatMessage   `json:"messages"`
	Temperature float64         `json:"temperature,omitempty"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Provider    string          `json:"provider,omitempty"`
	Stream      bool            `json:"stream,omitempty"`
	Metadata    map[string]any  `json:"metadata,omitempty"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type ChatResponse struct {
	ID                string   `json:"id"`
	Object            string   `json:"object"`
	Created           int64    `json:"created"`
	Model             string   `json:"model"`
	Provider          string   `json:"provider"`
	SystemFingerprint string   `json:"system_fingerprint,omitempty"`
	Choices           []Choice `json:"choices"`
	Usage             Usage    `json:"usage"`
	CacheHit          bool     `json:"cache_hit,omitempty"`
	LatencyMs         int64    `json:"latency_ms"`
	CostUSD           float64  `json:"cost_usd"`
}

type Choice struct {
	Index        int         `json:"index"`
	Message      ChatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code,omitempty"`
}

type AnalyticsQuery struct {
	StartTime string `form:"start_time"`
	EndTime   string `form:"end_time"`
	Model     string `form:"model"`
	Provider  string `form:"provider"`
	Limit     int    `form:"limit"`
	Offset    int    `form:"offset"`
}

type AnalyticsEntry struct {
	ID           string    `json:"id"`
	Timestamp    time.Time `json:"timestamp"`
	Model        string    `json:"model"`
	Provider     string    `json:"provider"`
	PromptTokens int       `json:"prompt_tokens"`
	OutputTokens int       `json:"output_tokens"`
	TotalTokens  int       `json:"total_tokens"`
	CostUSD      float64   `json:"cost_usd"`
	LatencyMs    int64     `json:"latency_ms"`
	CacheHit     bool      `json:"cache_hit"`
	APIKeyID     string    `json:"api_key_id"`
	Status       int       `json:"status"`
}

type AnalyticsResponse struct {
	Entries     []AnalyticsEntry `json:"entries"`
	TotalCount  int              `json:"total_count"`
	TotalCostUSD float64         `json:"total_cost_usd"`
	TotalTokens int              `json:"total_tokens"`
}

type APIKeyInfo struct {
	KeyID      string    `json:"key_id"`
	Label      string    `json:"label"`
	CreatedAt  time.Time `json:"created_at"`
	RequestCount int     `json:"request_count"`
	TotalCostUSD float64 `json:"total_cost_usd"`
}

type HealthResponse struct {
	Status    string            `json:"status"`
	Providers map[string]string `json:"providers"`
	Version   string            `json:"version"`
}

type EmbeddingRequest struct {
	Model    string  `json:"model"`
	Input    any     `json:"input"`
	EncodingFormat string `json:"encoding_format,omitempty"`
}

type EmbeddingResponse struct {
	Object    string      `json:"object"`
	Data      []Embedding `json:"data"`
	Model     string      `json:"model"`
	Provider  string      `json:"provider"`
	Usage     Usage       `json:"usage"`
	CostUSD   float64    `json:"cost_usd"`
	LatencyMs int64      `json:"latency_ms"`
}

type Embedding struct {
	Object    string    `json:"object"`
	Embedding []float64 `json:"embedding"`
	Index     int       `json:"index"`
}

type CacheStats struct {
	HitCount   int64   `json:"hit_count"`
	MissCount  int64   `json:"miss_count"`
	HitRate    float64 `json:"hit_rate"`
	CacheSize  int64   `json:"cache_size"`
}

type GatewayStats struct {
	TotalRequests    int64   `json:"total_requests"`
	TotalCostUSD     float64 `json:"total_cost_usd"`
	TotalTokens      int64   `json:"total_tokens"`
	AvgLatencyMs     float64 `json:"avg_latency_ms"`
	CacheStats       CacheStats `json:"cache_stats"`
	RequestByProvider map[string]int64 `json:"requests_by_provider"`
	RequestByModel    map[string]int64 `json:"requests_by_model"`
}

func NewRequestID() string {
	return uuid.New().String()
}
