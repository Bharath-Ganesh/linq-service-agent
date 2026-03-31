package availability

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/redis/go-redis/v9"
)

const redisKey = "fitloop:agent:available"

// Store tracks whether a human agent is accepting handoffs (Redis).
// If Redis is not configured, IsAvailable falls back to AGENT_AVAILABLE env (default true).
type Store struct {
	rdb *redis.Client
}

// New creates an availability store. Empty or invalid redisURL yields env-only fallback.
func New(redisURL string) *Store {
	if strings.TrimSpace(redisURL) == "" {
		log.Printf("[availability] no REDIS_URL — agent toggle uses AGENT_AVAILABLE env only")
		return &Store{}
	}
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Printf("[availability] invalid REDIS_URL: %v — using env fallback", err)
		return &Store{}
	}
	return &Store{rdb: redis.NewClient(opt)}
}

func envDefaultAvailable() bool {
	v := strings.TrimSpace(os.Getenv("AGENT_AVAILABLE"))
	if v == "" {
		return true
	}
	switch strings.ToLower(v) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

// IsAvailable returns whether handoffs should go to a human. Default true when unset.
func (s *Store) IsAvailable(ctx context.Context) bool {
	if s.rdb == nil {
		return envDefaultAvailable()
	}
	val, err := s.rdb.Get(ctx, redisKey).Result()
	if err == redis.Nil {
		return true
	}
	if err != nil {
		log.Printf("[availability] redis GET: %v — env fallback", err)
		return envDefaultAvailable()
	}
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

// SetAvailable persists availability. Requires Redis.
func (s *Store) SetAvailable(ctx context.Context, available bool) error {
	if s.rdb == nil {
		return fmt.Errorf("redis not configured: set REDIS_URL to enable the agent availability toggle")
	}
	v := "0"
	if available {
		v = "1"
	}
	if err := s.rdb.Set(ctx, redisKey, v, 0).Err(); err != nil {
		return fmt.Errorf("availability: %w", err)
	}
	return nil
}

// RedisConfigured is true when the dashboard can persist toggles.
func (s *Store) RedisConfigured() bool {
	return s.rdb != nil
}
