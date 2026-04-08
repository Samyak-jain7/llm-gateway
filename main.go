package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"
	"github.com/sj221097/llm-gateway/config"
	"github.com/sj221097/llm-gateway/handlers"
	"github.com/sj221097/llm-gateway/middleware"
	"github.com/sj221097/llm-gateway/services"
	"github.com/sj221097/llm-gateway/storage"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Initialize storage
	var store storage.Storage
	if cfg.StoragePath != "" {
		store, err = storage.NewJSONStorage(cfg.StoragePath)
		if err != nil {
			log.Printf("Warning: failed to load storage from %s: %v, using in-memory", cfg.StoragePath, err)
			store = storage.NewInMemoryStorage()
		}
	} else {
		store = storage.NewInMemoryStorage()
	}
	defer store.Close()

	// Initialize pricing
	pricing := services.NewPricingService()

	// Initialize cache
	cache, err := services.NewCacheService(cfg.RedisURL, cfg.SemanticCacheEnabled, cfg.SemanticCacheThreshold, pricing)
	if err != nil {
		log.Printf("Warning: cache initialization failed: %v, running without cache", err)
		cache = &services.CacheService{}
	}
	defer cache.Close()

	// Initialize LLM providers
	router := services.NewProviderRouter(cfg.OpenAIKey, cfg.AnthropicKey, cfg.DefaultRouting)

	// Initialize rate limiter
	rateLimiter := middleware.NewRateLimiter(cfg.RateLimitRequests, cfg.RateLimitWindow)

	// Setup Gin
	if cfg.LogLevel != "debug" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.LoggingMiddleware())
	r.Use(middleware.RequestIDMiddleware())
	r.Use(middleware.CORSMiddleware(cfg.CORSOrigins))

	// Auth and rate limiting for API routes
	r.Use(middleware.AuthMiddleware(cfg))
	r.Use(middleware.RateLimitMiddleware(rateLimiter))

	// Register handlers
	h := handlers.NewGatewayHandler(router, cache, store, pricing, rateLimiter)
	h.RegisterRoutes(r)

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("LLM Gateway starting on :%s", cfg.Port)
		if err := r.Run(":" + cfg.Port); err != nil {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	<-quit
	log.Println("Shutting down gateway...")
}

var _ = flag.String
