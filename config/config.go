package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                    string
	LogLevel                string
	OpenAIKey               string
	AnthropicKey           string
	RedisURL                string
	StoragePath             string
	RateLimitRequests       int
	RateLimitWindow         time.Duration
	SemanticCacheEnabled    bool
	SemanticCacheThreshold  float64
	DefaultRouting          map[string]string
	APIKeys                 map[string]bool
	CORSOrigins             []string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	port := getEnv("PORT", "8080")
	logLevel := getEnv("LOG_LEVEL", "info")
	openAIKey := getEnv("OPENAI_API_KEY", "")
	anthropicKey := getEnv("ANTHROPIC_API_KEY", "")
	redisURL := getEnv("REDIS_URL", "redis://localhost:6379/0")
	storagePath := getEnv("STORAGE_PATH", "")

	rateLimitReqs := 100
	if val := getEnv("RATE_LIMIT_REQUESTS", ""); val != "" {
		if v, err := strconv.Atoi(val); err == nil {
			rateLimitReqs = v
		}
	}

	rateLimitWindow := 60 * time.Second
	if val := getEnv("RATE_LIMIT_WINDOW_SECONDS", ""); val != "" {
		if v, err := strconv.Atoi(val); err == nil {
			rateLimitWindow = time.Duration(v) * time.Second
		}
	}

	semanticCache := getEnv("SEMANTIC_CACHE_ENABLED", "false") == "true"
	semanticCacheThreshold := 0.92
	if val := getEnv("SEMANTIC_CACHE_THRESHOLD", ""); val != "" {
		if v, err := strconv.ParseFloat(val, 64); err == nil {
			semanticCacheThreshold = v
		}
	}

	routing := parseRouting(getEnv("DEFAULT_ROUTING", ""))
	apiKeys := parseAPIKeys(getEnv("API_KEYS", ""))
	corsOrigins := parseOrigins(getEnv("CORS_ORIGINS", ""))

	return &Config{
		Port:                    port,
		LogLevel:                logLevel,
		OpenAIKey:               openAIKey,
		AnthropicKey:           anthropicKey,
		RedisURL:                redisURL,
		StoragePath:             storagePath,
		RateLimitRequests:       rateLimitReqs,
		RateLimitWindow:         rateLimitWindow,
		SemanticCacheEnabled:    semanticCache,
		SemanticCacheThreshold:  semanticCacheThreshold,
		DefaultRouting:          routing,
		APIKeys:                 apiKeys,
		CORSOrigins:             corsOrigins,
	}, nil
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func parseRouting(raw string) map[string]string {
	routing := make(map[string]string)
	if raw == "" {
		return routing
	}
	pairs := strings.Split(raw, ",")
	for _, pair := range pairs {
		kv := strings.Split(strings.TrimSpace(pair), "=")
		if len(kv) == 2 {
			routing[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
		}
	}
	return routing
}

func parseAPIKeys(raw string) map[string]bool {
	keys := make(map[string]bool)
	if raw == "" {
		return keys
	}
	for _, k := range strings.Split(raw, ",") {
		k = strings.TrimSpace(k)
		if k != "" {
			keys[k] = true
		}
	}
	return keys
}

func parseOrigins(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var origins []string
	for _, o := range strings.Split(raw, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			origins = append(origins, o)
		}
	}
	return origins
}
