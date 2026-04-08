package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sj221097/llm-gateway/config"
	"github.com/sj221097/llm-gateway/handlers"
	"github.com/sj221097/llm-gateway/middleware"
	"github.com/sj221097/llm-gateway/models"
	"github.com/sj221097/llm-gateway/services"
	"github.com/sj221097/llm-gateway/storage"
)

func setupTestRouter(cfg *config.Config) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.AuthMiddleware(cfg))

	router := services.NewProviderRouter(cfg.OpenAIKey, cfg.AnthropicKey, cfg.DefaultRouting)
	pricing := services.NewPricingService()
	store := storage.NewInMemoryStorage()
	cache := &services.CacheService{}
	rateLimiter := middleware.NewRateLimiter(cfg.RateLimitRequests, cfg.RateLimitWindow)

	h := handlers.NewGatewayHandler(router, cache, store, pricing, rateLimiter)
	h.RegisterRoutes(r)

	return r
}

func TestHealthEndpoint(t *testing.T) {
	cfg, _ := config.Load()
	r := setupTestRouter(cfg)

	req, _ := http.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)

	if resp["status"] == "" {
		t.Error("expected status field in response")
	}
}

func TestAuthMiddleware_MissingKey(t *testing.T) {
	cfg, _ := config.Load()
	r := setupTestRouter(cfg)

	req, _ := http.NewRequest("GET", "/v1/stats", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for missing key, got %d", w.Code)
	}
}

func TestAuthMiddleware_InvalidKey(t *testing.T) {
	cfg, _ := config.Load()
	r := setupTestRouter(cfg)

	req, _ := http.NewRequest("GET", "/v1/stats", nil)
	req.Header.Set("Authorization", "Bearer invalid-key")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for invalid key, got %d", w.Code)
	}
}

func TestAnalyticsEndpoint(t *testing.T) {
	cfg, _ := config.Load()
	r := setupTestRouter(cfg)

	req, _ := http.NewRequest("GET", "/v1/analytics?limit=10", nil)
	req.Header.Set("Authorization", "Bearer sk-test-key-1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)

	if resp["entries"] == nil {
		t.Error("expected entries field in analytics response")
	}
}

func TestStatsEndpoint(t *testing.T) {
	cfg, _ := config.Load()
	r := setupTestRouter(cfg)

	req, _ := http.NewRequest("GET", "/v1/stats", nil)
	req.Header.Set("Authorization", "Bearer sk-test-key-1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)

	if resp["total_requests"] == nil {
		t.Error("expected total_requests in stats")
	}
}

func TestChatCompletions_BadJSON(t *testing.T) {
	cfg, _ := config.Load()
	r := setupTestRouter(cfg)

	body := bytes.NewBufferString(`{"invalid": "json"}`)
	req, _ := http.NewRequest("POST", "/v1/chat/completions", body)
	req.Header.Set("Authorization", "Bearer sk-test-key-1")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest && w.Code != http.StatusInternalServerError {
		t.Errorf("expected 400 or 500 for bad JSON, got %d", w.Code)
	}
}

func TestRateLimiter(t *testing.T) {
	limiter := middleware.NewRateLimiter(3, 60)

	for i := 0; i < 3; i++ {
		if !limiter.Allow("test-key") {
			t.Errorf("request %d should be allowed", i+1)
		}
	}

	if limiter.Allow("test-key") {
		t.Error("4th request should be rate limited")
	}

	if !limiter.Allow("other-key") {
		t.Error("different key should not be rate limited")
	}
}

func TestPricingService(t *testing.T) {
	pricing := services.NewPricingService()

	cost := pricing.CostUSD("openai", "gpt-4o-mini", 1000, 500)
	if cost <= 0 {
		t.Error("cost should be positive")
	}

	cost2 := pricing.CostUSD("anthropic", "claude-3-haiku-20240307", 1000, 500)
	if cost2 <= 0 {
		t.Error("anthropic cost should be positive")
	}
}

func TestStorage(t *testing.T) {
	store := storage.NewInMemoryStorage()

	entries := []models.AnalyticsEntry{
		{
			ID:           "req-1",
			Model:        "gpt-4o-mini",
			Provider:     "openai",
			PromptTokens: 100,
			OutputTokens: 50,
			TotalTokens:  150,
			CostUSD:      0.0003,
			LatencyMs:    500,
			CacheHit:     false,
			APIKeyID:     "key-1",
			Status:       200,
		},
		{
			ID:           "req-2",
			Model:        "gpt-4o-mini",
			Provider:     "openai",
			PromptTokens: 200,
			OutputTokens: 100,
			TotalTokens:  300,
			CostUSD:      0.0006,
			LatencyMs:    600,
			CacheHit:     true,
			APIKeyID:     "key-1",
			Status:       200,
		},
	}

	for _, e := range entries {
		store.SaveRequest(e)
	}

	stats, err := store.GetStats()
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}

	if stats.TotalRequests != 2 {
		t.Errorf("expected 2 total requests, got %d", stats.TotalRequests)
	}
	if stats.TotalCostUSD != 0.0009 {
		t.Errorf("expected total cost 0.0009, got %f", stats.TotalCostUSD)
	}
	if stats.CacheStats.HitCount != 1 {
		t.Errorf("expected 1 cache hit, got %d", stats.CacheStats.HitCount)
	}

	q := models.AnalyticsQuery{Limit: 10}
	result, total, err := store.QueryRequests(q)
	if err != nil {
		t.Fatalf("QueryRequests failed: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total 2, got %d", total)
	}
	if len(result) != 2 {
		t.Errorf("expected 2 results, got %d", len(result))
	}
}

func TestCacheServiceDisabled(t *testing.T) {
	pricing := services.NewPricingService()
	cache, _ := services.NewCacheService("invalid-url", false, 0.92, pricing)

	if cache.IsEnabled() {
		t.Error("cache should be disabled for invalid URL")
	}

	ctx := context.Background()
	if _, ok := cache.Get(ctx, "model", nil); ok {
		t.Error("Get should return false when disabled")
	}
}

func TestProviderRouter(t *testing.T) {
	router := services.NewProviderRouter("", "", map[string]string{
		"gpt-4o-mini": "gpt-4o-mini",
	})

	_, _, err := router.Route("gpt-4o-mini")
	if err == nil {
		t.Error("expected error when no providers configured")
	}
}

func TestAuthMiddleware_ValidKey(t *testing.T) {
	cfg, _ := config.Load()
	r := setupTestRouter(cfg)

	req, _ := http.NewRequest("GET", "/v1/stats", nil)
	req.Header.Set("Authorization", "Bearer sk-test-key-1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code == http.StatusUnauthorized {
		t.Errorf("expected auth to pass with valid key, got 401")
	}
}
