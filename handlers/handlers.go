package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sj221097/llm-gateway/middleware"
	"github.com/sj221097/llm-gateway/models"
	"github.com/sj221097/llm-gateway/services"
	"github.com/sj221097/llm-gateway/storage"
)

type GatewayHandler struct {
	router      *services.ProviderRouter
	cache       *services.CacheService
	storage     storage.Storage
	pricing     *services.PricingService
	rateLimiter *middleware.RateLimiter
}

func NewGatewayHandler(
	router *services.ProviderRouter,
	cache *services.CacheService,
	storage storage.Storage,
	pricing *services.PricingService,
	rateLimiter *middleware.RateLimiter,
) *GatewayHandler {
	return &GatewayHandler{
		router:      router,
		cache:       cache,
		storage:     storage,
		pricing:     pricing,
		rateLimiter: rateLimiter,
	}
}

func (h *GatewayHandler) RegisterRoutes(r *gin.Engine) {
	r.GET("/health", h.Health)

	v1 := r.Group("/v1")
	{
		v1.POST("/chat/completions", h.ChatCompletions)
		v1.POST("/embeddings", h.Embeddings)
		v1.GET("/analytics", h.Analytics)
		v1.GET("/stats", h.Stats)
		v1.DELETE("/cache", h.InvalidateCache)
	}
}

func (h *GatewayHandler) Health(c *gin.Context) {
	status := h.router.Health()
	allConfigured := true
	for _, v := range status {
		if v == "not_configured" {
			allConfigured = false
		}
	}
	statusStr := "degraded"
	if allConfigured {
		statusStr = "healthy"
	}

	c.JSON(http.StatusOK, models.HealthResponse{
		Status:    statusStr,
		Providers: status,
		Version:   "1.0.0",
	})
}

func (h *GatewayHandler) ChatCompletions(c *gin.Context) {
	start := time.Now()

	var req models.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error: models.ErrorDetail{
				Message: "Invalid request body: " + err.Error(),
				Type:    "invalid_request_error",
			},
		})
		return
	}

	if req.Model == "" {
		req.Model = "gpt-4o-mini"
	}

	ctx := c.Request.Context()

	// Try semantic cache
	if h.cache.IsEnabled() {
		var lastUserPrompt string
		for i := len(req.Messages) - 1; i >= 0; i-- {
			if req.Messages[i].Role == "user" {
				lastUserPrompt = req.Messages[i].Content
				break
			}
		}
		if lastUserPrompt != "" {
			if cached, ok := h.cache.GetSemantic(ctx, req.Model, lastUserPrompt); ok {
				var cachedResp models.ChatResponse
				if json.Unmarshal(cached, &cachedResp) == nil {
					cachedResp.CacheHit = true
					cachedResp.LatencyMs = time.Since(start).Milliseconds()
					h.storage.IncrementCacheHit()
					h.saveAnalytics(c, &cachedResp, time.Since(start), true)
					c.JSON(http.StatusOK, cachedResp)
					return
				}
			}
			h.storage.IncrementCacheMiss()
		}
	}

	// Route to provider
	provider, model, err := h.router.Route(req.Model)
	if err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error: models.ErrorDetail{Message: err.Error(), Type: "provider_error"},
		})
		return
	}
	req.Model = model

	resp, err := provider.Chat(ctx, req)
	if err != nil {
		h.saveAnalytics(c, nil, time.Since(start), false)
		c.JSON(http.StatusBadGateway, models.ErrorResponse{
			Error: models.ErrorDetail{Message: err.Error(), Type: "provider_error"},
		})
		return
	}

	elapsed := time.Since(start)
	resp.LatencyMs = elapsed.Milliseconds()
	resp.CostUSD = h.pricing.CostUSD(resp.Provider, resp.Model, resp.Usage.PromptTokens, resp.Usage.CompletionTokens)

	// Cache the response
	if h.cache.IsEnabled() && !resp.CacheHit {
		if data, err := json.Marshal(resp); err == nil {
			var lastUserPrompt string
			for i := len(req.Messages) - 1; i >= 0; i-- {
				if req.Messages[i].Role == "user" {
					lastUserPrompt = req.Messages[i].Content
					break
				}
			}
			if lastUserPrompt != "" {
				h.cache.SetSemantic(ctx, req.Model, lastUserPrompt, data)
			}
		}
	}

	h.saveAnalytics(c, resp, elapsed, false)
	c.JSON(http.StatusOK, resp)
}

func (h *GatewayHandler) saveAnalytics(c *gin.Context, resp *models.ChatResponse, elapsed time.Duration, cacheHit bool) {
	apiKey, _ := c.Get("api_key")
	reqModel := "unknown"
	reqProvider := "unknown"
	promptTokens := 0
	outputTokens := 0
	status := 200

	if resp != nil {
		reqModel = resp.Model
		reqProvider = resp.Provider
		promptTokens = resp.Usage.PromptTokens
		outputTokens = resp.Usage.CompletionTokens
	} else {
		status = 500
	}

	entry := models.AnalyticsEntry{
		ID:            models.NewRequestID(),
		Timestamp:     time.Now(),
		Model:         reqModel,
		Provider:      reqProvider,
		PromptTokens:  promptTokens,
		OutputTokens:  outputTokens,
		TotalTokens:   promptTokens + outputTokens,
		CostUSD:       0,
		LatencyMs:     elapsed.Milliseconds(),
		CacheHit:      cacheHit,
		APIKeyID:      apiKey.(string),
		Status:        status,
	}

	if resp != nil {
		entry.CostUSD = resp.CostUSD
	}

	go h.storage.SaveRequest(entry)
}

func (h *GatewayHandler) Embeddings(c *gin.Context) {
	start := time.Now()

	var req models.EmbeddingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error: models.ErrorDetail{Message: "Invalid request: " + err.Error(), Type: "invalid_request_error"},
		})
		return
	}

	if req.Model == "" {
		req.Model = "text-embedding-3-small"
	}

	provider, model, err := h.router.Route(req.Model)
	if err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error: models.ErrorDetail{Message: err.Error(), Type: "provider_error"},
		})
		return
	}
	req.Model = model

	resp, err := provider.Embeddings(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusBadGateway, models.ErrorResponse{
			Error: models.ErrorDetail{Message: err.Error(), Type: "provider_error"},
		})
		return
	}

	elapsed := time.Since(start)
	resp.LatencyMs = elapsed.Milliseconds()
	resp.CostUSD = h.pricing.CostUSD(resp.Provider, resp.Model, resp.Usage.PromptTokens, 0)

	c.JSON(http.StatusOK, resp)
}

func (h *GatewayHandler) Analytics(c *gin.Context) {
	var q models.AnalyticsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	entries, total, err := h.storage.QueryRequests(q)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var totalCost float64
	var totalTokens int
	for _, e := range entries {
		totalCost += e.CostUSD
		totalTokens += e.TotalTokens
	}

	c.JSON(http.StatusOK, models.AnalyticsResponse{
		Entries:      entries,
		TotalCount:   total,
		TotalCostUSD: totalCost,
		TotalTokens:  totalTokens,
	})
}

func (h *GatewayHandler) Stats(c *gin.Context) {
	stats, err := h.storage.GetStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

func (h *GatewayHandler) InvalidateCache(c *gin.Context) {
	pattern := c.DefaultQuery("pattern", "*")
	if err := h.cache.InvalidatePattern(context.Background(), pattern); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "Cache invalidated"})
}
