package scheduler

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/fitloop/api/internal/lead"
	"github.com/redis/go-redis/v9"
)

const (
	followUpQueueKey    = "fitloop:followup:queue"
	followUpDataPrefix  = "fitloop:followup:data:"
	followUpDelayHours  = 24
)

// Scheduler manages delayed follow-up messages via a Redis sorted set.
// Score = Unix timestamp when the message should be sent.
type Scheduler struct {
	rdb *redis.Client
}

// NewScheduler creates a new Redis-backed scheduler.
// If redisURL is empty, returns a no-op scheduler (for local dev without Redis).
func NewScheduler(redisURL string) *Scheduler {
	if redisURL == "" {
		log.Printf("[scheduler] no REDIS_URL set — follow-up queue disabled")
		return &Scheduler{}
	}
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Printf("[scheduler] invalid REDIS_URL: %v — queue disabled", err)
		return &Scheduler{}
	}
	return &Scheduler{rdb: redis.NewClient(opt)}
}

// MaybeQueue schedules a 24-hour follow-up for abandoned decision-stage leads.
func (s *Scheduler) MaybeQueue(ctx context.Context, customer *lead.Customer, sig lead.Signal) {
	if s.rdb == nil {
		return
	}
	if sig.Stage != lead.StageDecision || sig.Sentiment == "positive" {
		return
	}

	sendAt := time.Now().Add(followUpDelayHours * time.Hour)
	key := followUpDataPrefix + customer.ID

	// Store follow-up metadata
	pipe := s.rdb.Pipeline()
	pipe.HSet(ctx, key,
		"phone", customer.Phone,
		"message", "Hey! Just wanted to check in — can I help you complete your FitLoop order? 🏃",
	)
	pipe.ExpireAt(ctx, key, sendAt.Add(2*time.Hour))
	pipe.ZAdd(ctx, followUpQueueKey, redis.Z{
		Score:  float64(sendAt.Unix()),
		Member: customer.ID,
	})
	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("[scheduler] queue follow-up error: %v", err)
		return
	}
	log.Printf("[scheduler] queued follow-up for %s at %s", customer.Phone, sendAt.Format(time.RFC3339))
}

// PollAndSend processes due follow-ups from the queue.
// Call this in a background goroutine.
func (s *Scheduler) PollAndSend(ctx context.Context, sendFn func(ctx context.Context, phone, message string) error) {
	if s.rdb == nil {
		return
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.processDue(ctx, sendFn)
		}
	}
}

func (s *Scheduler) processDue(ctx context.Context, sendFn func(ctx context.Context, phone, message string) error) {
	now := float64(time.Now().Unix())
	// Get all members with score <= now
	members, err := s.rdb.ZRangeByScore(ctx, followUpQueueKey, &redis.ZRangeBy{
		Min: "-inf",
		Max: fmt.Sprintf("%f", now),
	}).Result()
	if err != nil {
		log.Printf("[scheduler] poll error: %v", err)
		return
	}

	for _, customerID := range members {
		key := followUpDataPrefix + customerID
		data, err := s.rdb.HGetAll(ctx, key).Result()
		if err != nil || len(data) == 0 {
			s.rdb.ZRem(ctx, followUpQueueKey, customerID)
			continue
		}

		phone := data["phone"]
		message := data["message"]
		if phone == "" || message == "" {
			s.rdb.ZRem(ctx, followUpQueueKey, customerID)
			continue
		}

		if err := sendFn(ctx, phone, message); err != nil {
			log.Printf("[scheduler] send follow-up to %s error: %v", phone, err)
			continue
		}
		log.Printf("[scheduler] sent follow-up to %s", phone)

		// Remove from queue and clean up data
		s.rdb.ZRem(ctx, followUpQueueKey, customerID)
		s.rdb.Del(ctx, key)
	}
}
