package handoff

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"

	"github.com/fitloop/api/internal/convo"
	"github.com/fitloop/api/internal/lead"
	linqclient "github.com/fitloop/api/internal/linq"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SoftEscalationMessage is sent via Linq when the conversation is handed to a human (customer-friendly; no internal jargon).
const SoftEscalationMessage = "Thanks for your patience — I'll be with you shortly."

// ShouldEscalate determines whether AI should hand off (keyword / funnel heuristics; Groq threshold is applied in the webhook).
func ShouldEscalate(sig lead.Signal, thread *convo.Thread) bool {
	if sig.EscalateFlag {
		return true
	}
	// Latest funnel stage from keywords — risk must always be eligible for human inbox.
	if sig.Stage == lead.StageRisk {
		return true
	}
	if sig.Stage == lead.StageDecision && thread.DecisionMessageCount() >= 3 {
		return true
	}
	return false
}

// Service handles customer escalation and agent notifications.
type Service struct {
	db    *pgxpool.Pool
	linq  *linqclient.Client
	convo *convo.Store
}

// NewService creates a new handoff service backed by Postgres.
func NewService(db *pgxpool.Pool, linq *linqclient.Client, convo *convo.Store) *Service {
	return &Service{db: db, linq: linq, convo: convo}
}

// HasOpenHandoff reports whether this customer already has an unresolved escalation.
func (s *Service) HasOpenHandoff(ctx context.Context, customerID string) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM handoffs WHERE customer_id = $1 AND resolved = false)`
	var exists bool
	if err := s.db.QueryRow(ctx, q, customerID).Scan(&exists); err != nil {
		return false, fmt.Errorf("handoff: has open: %w", err)
	}
	return exists, nil
}

// OpenCount returns the number of unresolved handoffs.
func (s *Service) OpenCount(ctx context.Context) (int, error) {
	const q = `SELECT COUNT(*)::int FROM handoffs WHERE resolved = false`
	var n int
	if err := s.db.QueryRow(ctx, q).Scan(&n); err != nil {
		return 0, fmt.Errorf("handoff: open count: %w", err)
	}
	return n, nil
}

// Escalate creates a handoff row first, pauses AI, then sends the soft line.
// If insert fails, we return an error and do not claim success (avoids SMS + ai_paused with no inbox row).
func (s *Service) Escalate(ctx context.Context, customer *lead.Customer, trigger string) error {
	handoffID, err := s.createHandoff(ctx, customer.ID, trigger)
	if err != nil {
		return fmt.Errorf("handoff: create: %w", err)
	}
	log.Printf("[handoff] created handoff %s for customer %s (%s)", handoffID, customer.Phone, trigger)

	if err := s.convo.SetAIPausedByCustomerID(ctx, customer.ID, true); err != nil {
		log.Printf("[handoff] set ai_paused: %v", err)
	}

	if err := s.linq.SendMessage(ctx, customer.Phone, SoftEscalationMessage); err != nil {
		// Handoff row exists; agent must still see the inbox. Log for ops — SMS may retry from dashboard.
		log.Printf("[handoff] send soft line failed (handoff %s still open): %v", handoffID, err)
	}
	return nil
}

func (s *Service) createHandoff(ctx context.Context, customerID, trigger string) (string, error) {
	const q = `
		INSERT INTO handoffs (customer_id, trigger)
		VALUES ($1, $2)
		RETURNING id`
	var id string
	if err := s.db.QueryRow(ctx, q, customerID, trigger).Scan(&id); err != nil {
		return "", fmt.Errorf("handoff: create: %w", err)
	}
	return id, nil
}

// ListOpen returns unresolved handoffs with full transcripts for the agent inbox.
func (s *Service) ListOpen(ctx context.Context) ([]HandoffRow, error) {
	const q = `
		SELECT h.id, h.customer_id::text, c.phone, COALESCE(c.name,''), h.trigger, h.created_at::text,
		       COALESCE(conv.thread, '[]'::jsonb),
		       (SELECT COUNT(*)::int FROM lead_signals ls WHERE ls.customer_id = h.customer_id),
		       (SELECT MAX(ls2.sentiment_score) FROM lead_signals ls2 WHERE ls2.customer_id = h.customer_id),
		       CASE WHEN h.first_agent_reply_at IS NOT NULL
		            THEN (EXTRACT(EPOCH FROM (h.first_agent_reply_at - h.created_at)))::int
		            ELSE NULL END
		FROM handoffs h
		JOIN customers c ON c.id = h.customer_id
		LEFT JOIN conversations conv ON conv.customer_id = h.customer_id
		WHERE h.resolved = false
		ORDER BY h.created_at DESC
		LIMIT 100`

	rows, err := s.db.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("handoff: list open: %w", err)
	}
	defer rows.Close()

	var result []HandoffRow
	for rows.Next() {
		var r HandoffRow
		var raw []byte
		var peak sql.NullFloat64
		var respSec sql.NullInt64
		if err := rows.Scan(&r.ID, &r.CustomerID, &r.Phone, &r.CustomerName, &r.Trigger, &r.CreatedAt, &raw, &r.SignalCount, &peak, &respSec); err != nil {
			log.Printf("[handoff] list scan row: %v", err)
			continue
		}
		if peak.Valid {
			v := peak.Float64
			r.PeakScore = &v
		}
		if respSec.Valid && respSec.Int64 >= 0 {
			s := int(respSec.Int64)
			r.FirstResponseSeconds = &s
		}
		if err := json.Unmarshal(raw, &r.Messages); err != nil {
			r.Messages = nil
		}
		if r.Messages == nil {
			r.Messages = []convo.Message{}
		}
		result = append(result, r)
	}
	if result == nil {
		return []HandoffRow{}, nil
	}
	return result, nil
}

// LookupOpen returns phone and customer ID for an open handoff (agent reply).
func (s *Service) LookupOpen(ctx context.Context, handoffID string) (phone, customerID string, err error) {
	const q = `
		SELECT c.phone, h.customer_id::text
		FROM handoffs h
		JOIN customers c ON c.id = h.customer_id
		WHERE h.id = $1 AND h.resolved = false`
	err = s.db.QueryRow(ctx, q, handoffID).Scan(&phone, &customerID)
	if err != nil {
		return "", "", fmt.Errorf("handoff: lookup open: %w", err)
	}
	return phone, customerID, nil
}

// RecordFirstAgentReply sets first_agent_reply_at once (SLA / leadership demo).
func (s *Service) RecordFirstAgentReply(ctx context.Context, handoffID string) error {
	_, err := s.db.Exec(ctx, `
		UPDATE handoffs SET first_agent_reply_at = COALESCE(first_agent_reply_at, NOW())
		WHERE id = $1::uuid AND resolved = false`, handoffID)
	if err != nil {
		return fmt.Errorf("handoff: first agent reply: %w", err)
	}
	return nil
}

// Resolve marks the handoff resolved and releases the conversation back to the AI.
// Returns the customer UUID and whether this request flipped resolved from false→true
// (caller may log a fresh lead signal so the dashboard no longer shows the old risk stage).
func (s *Service) Resolve(ctx context.Context, handoffID string) (customerID string, newlyResolved bool, err error) {
	if err := s.db.QueryRow(ctx, `SELECT customer_id::text FROM handoffs WHERE id = $1::uuid`, handoffID).Scan(&customerID); err != nil {
		return "", false, fmt.Errorf("handoff: find handoff: %w", err)
	}
	tag, err := s.db.Exec(ctx, `UPDATE handoffs SET resolved = true WHERE id = $1::uuid AND resolved = false`, handoffID)
	if err != nil {
		return "", false, fmt.Errorf("handoff: resolve: %w", err)
	}
	newlyResolved = tag.RowsAffected() > 0
	if err := s.convo.SetAIPausedByCustomerID(ctx, customerID, false); err != nil {
		return "", false, fmt.Errorf("handoff: release ai: %w", err)
	}
	return customerID, newlyResolved, nil
}

// HandoffRow is returned by ListOpen (includes transcript).
type HandoffRow struct {
	ID           string          `json:"id"`
	CustomerID   string          `json:"customerId"`
	Phone        string          `json:"phone"`
	CustomerName string          `json:"customerName"`
	Trigger      string          `json:"trigger"`
	CreatedAt    string          `json:"createdAt"`
	Messages     []convo.Message `json:"messages"`
	SignalCount  int             `json:"signalCount"`
	PeakScore    *float64        `json:"peakScore,omitempty"` // max negativity across lead_signals
	// FirstResponseSeconds is seconds from handoff created_at to first agent reply (when replied).
	FirstResponseSeconds *int `json:"firstResponseSeconds,omitempty"`
}
