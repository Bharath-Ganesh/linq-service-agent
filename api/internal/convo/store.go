package convo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	phonetool "github.com/fitloop/api/internal/phone"
)

const maxThreadTurns = 20

// Message is a single turn in a conversation thread.
type Message struct {
	Role           string    `json:"role"` // "user" | "assistant" | "agent"
	Content        string    `json:"content"`
	Timestamp      time.Time `json:"ts"`
	SentimentScore *float64  `json:"sentimentScore,omitempty"` // Groq negativity 0–1 on user turns
	SentimentLabel string    `json:"sentimentLabel,omitempty"` // positive | neutral | negative
}

// Thread holds all messages for a single customer conversation.
type Thread struct {
	Messages []Message
}

// Append adds a new message to the thread.
func (t *Thread) Append(m Message) {
	if m.Timestamp.IsZero() {
		m.Timestamp = time.Now().UTC()
	}
	t.Messages = append(t.Messages, m)
}

// Truncated returns a new Thread with at most maxThreadTurns messages
// (the most recent ones) to stay within Claude's context window.
func (t *Thread) Truncated() *Thread {
	if len(t.Messages) <= maxThreadTurns {
		return t
	}
	return &Thread{Messages: t.Messages[len(t.Messages)-maxThreadTurns:]}
}

// DecisionMessageCount returns the number of trailing user messages
// (approximation for stalled decision-stage conversations).
func (t *Thread) DecisionMessageCount() int {
	count := 0
	for i := len(t.Messages) - 1; i >= 0; i-- {
		if t.Messages[i].Role == "user" {
			count++
		} else {
			break
		}
	}
	return count
}

// NegativeSentimentStreak counts consecutive trailing messages with
// negative content markers (simple heuristic for Phase 1; enriched in Phase 4).
func (t *Thread) NegativeSentimentStreak() int {
	return 0 // Enriched in Phase 4
}

// Store is the Postgres-backed conversation thread store.
type Store struct {
	db *pgxpool.Pool
}

// NewStore creates a new Postgres-backed conversation store.
func NewStore(db *pgxpool.Pool) *Store {
	return &Store{db: db}
}

// LoadThread returns the conversation thread for the given customer phone.
// Returns an empty thread if no conversation exists yet.
func (s *Store) LoadThread(ctx context.Context, phone string) (*Thread, error) {
	phone = phonetool.ToE164(phone)
	if phone == "" {
		return &Thread{}, nil
	}
	const q = `
		SELECT c.thread
		FROM conversations c
		JOIN customers cu ON cu.id = c.customer_id
		WHERE cu.phone = $1`

	row := s.db.QueryRow(ctx, q, phone)
	var raw []byte
	if err := row.Scan(&raw); err != nil {
		// No conversation yet — return empty thread
		return &Thread{}, nil
	}

	var messages []Message
	if err := json.Unmarshal(raw, &messages); err != nil {
		return &Thread{}, fmt.Errorf("convo: unmarshal thread: %w", err)
	}
	return &Thread{Messages: messages}, nil
}

// SaveThread upserts the conversation thread for the given customer phone.
func (s *Store) SaveThread(ctx context.Context, phone string, thread *Thread) error {
	phone = phonetool.ToE164(phone)
	if phone == "" {
		return fmt.Errorf("convo: empty phone")
	}
	raw, err := json.Marshal(thread.Messages)
	if err != nil {
		return fmt.Errorf("convo: marshal thread: %w", err)
	}

	const q = `
		INSERT INTO conversations (customer_id, thread, updated_at)
		SELECT id, $2::JSONB, NOW() FROM customers WHERE phone = $1
		ON CONFLICT (customer_id) DO UPDATE SET thread = $2::JSONB, updated_at = NOW()`

	if _, err := s.db.Exec(ctx, q, phone, raw); err != nil {
		return fmt.Errorf("convo: save thread: %w", err)
	}
	return nil
}

// GetMessages returns the messages for a customer by customer UUID (for dashboard).
func (s *Store) GetMessages(ctx context.Context, customerID string) ([]Message, error) {
	const q = `SELECT thread FROM conversations WHERE customer_id = $1`
	row := s.db.QueryRow(ctx, q, customerID)
	var raw []byte
	if err := row.Scan(&raw); err != nil {
		return []Message{}, nil
	}
	var messages []Message
	if err := json.Unmarshal(raw, &messages); err != nil {
		return nil, fmt.Errorf("convo: unmarshal thread: %w", err)
	}
	return messages, nil
}

// IsAIPaused returns true when the conversation is escalated and the assistant must stay silent.
func (s *Store) IsAIPaused(ctx context.Context, phone string) (bool, error) {
	phone = phonetool.ToE164(phone)
	if phone == "" {
		return false, nil
	}
	const q = `
		SELECT COALESCE(c.ai_paused, false)
		FROM conversations c
		JOIN customers cu ON cu.id = c.customer_id
		WHERE cu.phone = $1`
	var paused bool
	err := s.db.QueryRow(ctx, q, phone).Scan(&paused)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return paused, nil
}

// SetAIPausedByCustomerID sets the escalation / AI silence flag for a customer's conversation row.
func (s *Store) SetAIPausedByCustomerID(ctx context.Context, customerID string, paused bool) error {
	const q = `
		UPDATE conversations SET ai_paused = $2, updated_at = NOW() WHERE customer_id = $1`
	tag, err := s.db.Exec(ctx, q, customerID, paused)
	if err != nil {
		return fmt.Errorf("convo: set ai_paused: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// Row may not exist yet; create stub conversation
		const ins = `
			INSERT INTO conversations (customer_id, thread, ai_paused, updated_at)
			VALUES ($1, '[]'::JSONB, $2, NOW())
			ON CONFLICT (customer_id) DO UPDATE SET ai_paused = EXCLUDED.ai_paused, updated_at = NOW()`
		if _, err := s.db.Exec(ctx, ins, customerID, paused); err != nil {
			return fmt.Errorf("convo: upsert ai_paused: %w", err)
		}
	}
	return nil
}

// LatestInboundAtByPhone returns the most recent user message timestamp for a phone, if any.
func (s *Store) LatestInboundAtByPhone(ctx context.Context, phone string) (*time.Time, error) {
	thread, err := s.LoadThread(ctx, phone)
	if err != nil {
		return nil, err
	}
	for i := len(thread.Messages) - 1; i >= 0; i-- {
		m := thread.Messages[i]
		if m.Role != "user" {
			continue
		}
		ts := m.Timestamp
		if ts.IsZero() {
			return nil, nil
		}
		return &ts, nil
	}
	return nil, nil
}
