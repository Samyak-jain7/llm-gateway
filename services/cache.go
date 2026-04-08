package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type CacheService struct {
	client    *redis.Client
	enabled   bool
	threshold float64
	Pricing   *PricingService
}

func NewCacheService(redisURL string, enabled bool, threshold float64, pricing *PricingService) (*CacheService, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return &CacheService{enabled: false, threshold: threshold, Pricing: pricing}, nil
	}
	client := redis.NewClient(opts)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		client.Close()
		return &CacheService{enabled: false, threshold: threshold, Pricing: pricing}, nil
	}

	return &CacheService{
		client:    client,
		enabled:   enabled,
		threshold: threshold,
		Pricing:   pricing,
	}, nil
}

func (s *CacheService) IsEnabled() bool {
	return s.enabled && s.client != nil
}

func (s *CacheService) buildCacheKey(model string, messages []map[string]interface{}) string {
	data, _ := json.Marshal(map[string]interface{}{
		"model":    model,
		"messages": messages,
	})
	hash := sha256.Sum256(data)
	return "llm:cache:" + hex.EncodeToString(hash[:])
}

func (s *CacheService) Get(ctx context.Context, model string, messages []map[string]interface{}) ([]byte, bool) {
	if !s.IsEnabled() {
		return nil, false
	}
	key := s.buildCacheKey(model, messages)
	val, err := s.client.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	return val, true
}

func (s *CacheService) Set(ctx context.Context, model string, messages []map[string]interface{}, response []byte) {
	if !s.IsEnabled() {
		return
	}
	key := s.buildCacheKey(model, messages)
	s.client.Set(ctx, key, response, 1*time.Hour)
}

func (s *CacheService) buildSemanticKey(model string, prompt string) string {
	promptNorm := strings.ToLower(strings.TrimSpace(prompt))
	if len(promptNorm) > 200 {
		promptNorm = promptNorm[:200]
	}
	hash := sha256.Sum256([]byte(promptNorm + ":" + model))
	return "llm:semantic:" + hex.EncodeToString(hash[:])
}

func (s *CacheService) GetSemantic(ctx context.Context, model string, prompt string) ([]byte, bool) {
	if !s.IsEnabled() {
		return nil, false
	}
	key := s.buildSemanticKey(model, prompt)
	val, err := s.client.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	return val, true
}

func (s *CacheService) SetSemantic(ctx context.Context, model string, prompt string, response []byte) {
	if !s.IsEnabled() {
		return
	}
	key := s.buildSemanticKey(model, prompt)
	s.client.Set(ctx, key, response, 30*time.Minute)
}

func (s *CacheService) InvalidatePattern(ctx context.Context, pattern string) error {
	if !s.IsEnabled() {
		return nil
	}
	iter := s.client.Scan(ctx, 0, "llm:"+pattern+":*", 100).Iterator()
	for iter.Next(ctx) {
		s.client.Del(ctx, iter.Val())
	}
	return iter.Err()
}

func (s *CacheService) Close() error {
	if s.client != nil {
		return s.client.Close()
	}
	return nil
}

func (s *CacheService) Stats(ctx context.Context) (hits, misses, size int64, err error) {
	if !s.IsEnabled() {
		return 0, 0, 0, nil
	}
	iter := s.client.Scan(ctx, 0, "llm:cache:*", 0).Iterator()
	var count int64
	for iter.Next(ctx) {
		count++
	}
	size = count

	hitsKey := "llm:stats:hits"
	missesKey := "llm:stats:misses"
	hits, _ = s.client.Get(ctx, hitsKey).Int64()
	misses, _ = s.client.Get(ctx, missesKey).Int64()
	return hits, misses, size, nil
}

// SemanticScore computes keyword-bag cosine similarity between two prompts
func SemanticScore(prompt1, prompt2 string) float64 {
	words1 := wordBag(prompt1)
	words2 := wordBag(prompt2)

	if len(words1) == 0 || len(words2) == 0 {
		return 0
	}

	var overlap float64
	for w1, c1 := range words1 {
		if c2, ok := words2[w1]; ok {
			overlap += float64(minInt(c1, c2))
		}
	}

	norm1 := 0.0
	for _, c := range words1 {
		norm1 += float64(c * c)
	}
	norm1 = math.Sqrt(norm1)

	norm2 := 0.0
	for _, c := range words2 {
		norm2 += float64(c * c)
	}
	norm2 = math.Sqrt(norm2)

	if norm1 == 0 || norm2 == 0 {
		return 0
	}

	return overlap / (norm1 * norm2)
}

func wordBag(text string) map[string]int {
	bag := make(map[string]int)
	words := strings.Fields(strings.ToLower(text))
	for _, w := range words {
		w = strings.Trim(w, ".,!?;:\"'()[]{}")
		if len(w) > 2 {
			bag[w]++
		}
	}
	return bag
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

var _ CacheServiceInterface = (*CacheService)(nil)

type CacheServiceInterface interface {
	IsEnabled() bool
	Get(ctx context.Context, model string, messages []map[string]interface{}) ([]byte, bool)
	Set(ctx context.Context, model string, messages []map[string]interface{}, response []byte)
	GetSemantic(ctx context.Context, model string, prompt string) ([]byte, bool)
	SetSemantic(ctx context.Context, model string, prompt string, response []byte)
	InvalidatePattern(ctx context.Context, pattern string) error
	Close() error
	Stats(ctx context.Context) (int64, int64, int64, error)
}
