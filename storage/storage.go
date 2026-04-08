package storage

import (
	"encoding/json"
	"math"
	"os"
	"sync"
	"time"

	"github.com/sj221097/llm-gateway/models"
)

type Storage interface {
	SaveRequest(entry models.AnalyticsEntry) error
	QueryRequests(q models.AnalyticsQuery) ([]models.AnalyticsEntry, int, error)
	GetStats() (*models.GatewayStats, error)
	GetCacheStats() (hits, misses int64, size int64)
	IncrementCacheHit()
	IncrementCacheMiss()
	Close() error
}

// InMemoryStorage implements Storage interface
type InMemoryStorage struct {
	mu       sync.RWMutex
	requests []models.AnalyticsEntry
	idx      map[string]int

	cacheHits   int64
	cacheMisses int64

	totalRequests int64
	totalCostUSD float64
	totalTokens  int64
	latencySumMs int64
	byProvider   map[string]int64
	byModel     map[string]int64
}

func NewInMemoryStorage() *InMemoryStorage {
	return &InMemoryStorage{
		requests:   []models.AnalyticsEntry{},
		idx:        make(map[string]int),
		byProvider: make(map[string]int64),
		byModel:    make(map[string]int64),
	}
}

func (s *InMemoryStorage) SaveRequest(entry models.AnalyticsEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.idx[entry.ID] = len(s.requests)
	s.requests = append(s.requests, entry)
	s.totalRequests++
	s.totalCostUSD += entry.CostUSD
	s.totalTokens += int64(entry.TotalTokens)
	s.latencySumMs += entry.LatencyMs
	s.byProvider[entry.Provider]++
	s.byModel[entry.Model]++
	if entry.CacheHit {
		s.cacheHits++
	} else {
		s.cacheMisses++
	}
	return nil
}

func (s *InMemoryStorage) QueryRequests(q models.AnalyticsQuery) ([]models.AnalyticsEntry, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var filtered []models.AnalyticsEntry
	for _, e := range s.requests {
		if q.Model != "" && e.Model != q.Model {
			continue
		}
		if q.Provider != "" && e.Provider != q.Provider {
			continue
		}
		if q.StartTime != "" {
			if t, err := time.Parse(time.RFC3339, q.StartTime); err == nil && e.Timestamp.Before(t) {
				continue
			}
		}
		if q.EndTime != "" {
			if t, err := time.Parse(time.RFC3339, q.EndTime); err == nil && e.Timestamp.After(t) {
				continue
			}
		}
		filtered = append(filtered, e)
	}

	total := len(filtered)

	limit := q.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}

	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	if offset > len(filtered) {
		return []models.AnalyticsEntry{}, total, nil
	}

	end := offset + limit
	if end > len(filtered) {
		end = len(filtered)
	}

	return filtered[offset:end], total, nil
}

func (s *InMemoryStorage) GetStats() (*models.GatewayStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	avgLat := float64(0)
	if s.totalRequests > 0 {
		avgLat = float64(s.latencySumMs) / float64(s.totalRequests)
	}

	totalCache := s.cacheHits + s.cacheMisses
	hitRate := float64(0)
	if totalCache > 0 {
		hitRate = float64(s.cacheHits) / float64(totalCache)
	}

	return &models.GatewayStats{
		TotalRequests:    s.totalRequests,
		TotalCostUSD:     s.totalCostUSD,
		TotalTokens:      s.totalTokens,
		AvgLatencyMs:    math.Round(avgLat*100) / 100,
		CacheStats: models.CacheStats{
			HitCount:  s.cacheHits,
			MissCount: s.cacheMisses,
			HitRate:   math.Round(hitRate*10000) / 100,
			CacheSize: int64(len(s.requests)),
		},
		RequestByProvider: s.byProvider,
		RequestByModel:   s.byModel,
	}, nil
}

func (s *InMemoryStorage) GetCacheStats() (int64, int64, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cacheHits, s.cacheMisses, int64(len(s.requests))
}

func (s *InMemoryStorage) IncrementCacheHit() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cacheHits++
}

func (s *InMemoryStorage) IncrementCacheMiss() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cacheMisses++
}

func (s *InMemoryStorage) Close() error {
	return nil
}

// JSONStorage wraps InMemoryStorage with file persistence
type JSONStorage struct {
	path string
	*InMemoryStorage
}

func NewJSONStorage(path string) (*JSONStorage, error) {
	mem := NewInMemoryStorage()
	if path == "" {
		return &JSONStorage{path: "", InMemoryStorage: mem}, nil
	}

	data, err := os.ReadFile(path)
	if err == nil && len(data) > 0 {
		var entries []models.AnalyticsEntry
		if json.Unmarshal(data, &entries) == nil {
			for _, e := range entries {
				mem.idx[e.ID] = len(mem.requests)
				mem.requests = append(mem.requests, e)
				mem.totalRequests++
				mem.totalCostUSD += e.CostUSD
				mem.totalTokens += int64(e.TotalTokens)
				mem.latencySumMs += e.LatencyMs
				mem.byProvider[e.Provider]++
				mem.byModel[e.Model]++
				if e.CacheHit {
					mem.cacheHits++
				} else {
					mem.cacheMisses++
				}
			}
		}
	}

	return &JSONStorage{path: path, InMemoryStorage: mem}, nil
}

func (s *JSONStorage) persist() error {
	if s.path == "" {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := json.MarshalIndent(s.requests, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0644)
}

func (s *JSONStorage) SaveRequest(entry models.AnalyticsEntry) error {
	s.InMemoryStorage.SaveRequest(entry)
	go s.persist()
	return nil
}

func (s *JSONStorage) Close() error {
	return s.persist()
}
