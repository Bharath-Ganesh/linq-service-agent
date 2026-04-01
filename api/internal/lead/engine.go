package lead

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	phonetool "github.com/fitloop/api/internal/phone"
)

// Engine manages customer profiles and lead signals backed by Postgres.
type Engine struct {
	db *pgxpool.Pool
}

// NewEngine creates a new Postgres-backed lead engine.
func NewEngine(db *pgxpool.Pool) *Engine {
	return &Engine{db: db}
}

// GetOrCreateCustomer upserts a customer row keyed by phone number.
func (e *Engine) GetOrCreateCustomer(ctx context.Context, phone string) (*Customer, error) {
	phone = phonetool.ToE164(phone)
	if phone == "" {
		return nil, fmt.Errorf("lead: empty phone")
	}
	const q = `
		INSERT INTO customers (phone)
		VALUES ($1)
		ON CONFLICT (phone) DO UPDATE SET updated_at = NOW()
		RETURNING id, phone, COALESCE(name,''), 
		          COALESCE(size_prefs::text,'{}'),
		          COALESCE(style_profile::text,'{}'),
		          COALESCE(purchase_history::text,'[]'),
		          COALESCE(current_signals,'')`

	row := e.db.QueryRow(ctx, q, phone)
	c := &Customer{}
	if err := row.Scan(&c.ID, &c.Phone, &c.Name, &c.SizePrefs, &c.StyleProfile, &c.PurchaseHistory, &c.CurrentSignals); err != nil {
		return nil, fmt.Errorf("lead: get/create customer: %w", err)
	}
	return c, nil
}

// LogSignal writes a lead signal row to Postgres (sentimentScore optional: nil = omit column default).
func (e *Engine) LogSignal(ctx context.Context, customerID string, sig Signal, sentimentScore *float64) error {
	const q = `
		INSERT INTO lead_signals (customer_id, stage, category, sentiment, escalated, products, sentiment_score)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`

	if _, err := e.db.Exec(ctx, q,
		customerID,
		string(sig.Stage),
		sig.Category,
		sig.Sentiment,
		sig.EscalateFlag,
		sig.Products,
		sentimentScore,
	); err != nil {
		return fmt.Errorf("lead: log signal: %w", err)
	}
	return nil
}

// ListLeads returns all customers with their latest lead signal (if any).
// Customers created by outbound-only outreach appear with stage awareness and zero signals until inbound.
func (e *Engine) ListLeads(ctx context.Context, stage, sentiment string) ([]LeadRow, error) {
	args := []any{}
	where := ""
	argIdx := 1

	if stage != "" && stage != "all" {
		where += fmt.Sprintf(" AND COALESCE(ls.stage, 'awareness') = $%d", argIdx)
		args = append(args, stage)
		argIdx++
	}
	if sentiment != "" {
		where += fmt.Sprintf(" AND COALESCE(ls.sentiment, 'neutral') = $%d", argIdx)
		args = append(args, sentiment)
		argIdx++
	}

	q := fmt.Sprintf(`
		SELECT
			c.id, c.phone, COALESCE(c.name,''),
			COALESCE(ls.id::text, ''), COALESCE(ls.stage, 'awareness'), COALESCE(ls.category,''), COALESCE(ls.sentiment, 'neutral'),
			COALESCE(ls.escalated, false), COALESCE(ls.products, ARRAY[]::TEXT[]),
			COALESCE(ls.created_at::text, c.updated_at::text),
			(SELECT COUNT(*)::int FROM lead_signals x WHERE x.customer_id = c.id),
			COALESCE((SELECT MAX(created_at)::text FROM lead_signals y WHERE y.customer_id = c.id), c.updated_at::text),
			EXISTS(SELECT 1 FROM handoffs h WHERE h.customer_id=c.id AND h.resolved=false),
			COALESCE(NULLIF(TRIM(c.acquisition_source), ''), '')
		FROM customers c
		LEFT JOIN LATERAL (
			SELECT * FROM lead_signals WHERE customer_id = c.id ORDER BY created_at DESC LIMIT 1
		) ls ON true
		WHERE true %s
		ORDER BY 12 DESC
		LIMIT 200`, where)

	rows, err := e.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("lead: list leads: %w", err)
	}
	defer rows.Close()

	var leads []LeadRow
	for rows.Next() {
		var l LeadRow
		if err := rows.Scan(
			&l.CustomerID, &l.Phone, &l.Name,
			&l.SignalID, &l.Stage, &l.Category, &l.Sentiment,
			&l.Escalated, &l.Products,
			&l.SignalCreatedAt,
			&l.SignalCount, &l.LastActive, &l.HandoffPending,
			&l.AcquisitionSource,
		); err != nil {
			log.Printf("lead: scan row: %v", err)
			continue
		}
		leads = append(leads, l)
	}
	if leads == nil {
		return []LeadRow{}, nil
	}
	return leads, nil
}

// ListCustomersLatestRiskWithoutOpenHandoff returns customers whose most recent lead signal
// is stage "risk" and who have no unresolved handoff. Used when an agent goes on duty to
// pull those conversations into the inbox.
func (e *Engine) ListCustomersLatestRiskWithoutOpenHandoff(ctx context.Context) ([]Customer, error) {
	const q = `
		SELECT c.id::text, c.phone, COALESCE(c.name,''),
		       COALESCE(c.size_prefs::text,'{}'),
		       COALESCE(c.style_profile::text,'{}'),
		       COALESCE(c.purchase_history::text,'[]'),
		       COALESCE(c.current_signals,'')
		FROM customers c
		INNER JOIN LATERAL (
			SELECT stage
			FROM lead_signals
			WHERE customer_id = c.id
			ORDER BY created_at DESC
			LIMIT 1
		) latest ON latest.stage = 'risk'
		WHERE NOT EXISTS (
			SELECT 1 FROM handoffs h
			WHERE h.customer_id = c.id AND h.resolved = false
		)
		ORDER BY c.updated_at DESC`

	rows, err := e.db.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("lead: list risk backlog: %w", err)
	}
	defer rows.Close()

	var out []Customer
	for rows.Next() {
		var c Customer
		if err := rows.Scan(
			&c.ID, &c.Phone, &c.Name,
			&c.SizePrefs, &c.StyleProfile, &c.PurchaseHistory, &c.CurrentSignals,
		); err != nil {
			log.Printf("lead: risk backlog scan row: %v", err)
			continue
		}
		out = append(out, c)
	}
	if out == nil {
		return []Customer{}, nil
	}
	return out, nil
}

// SetAcquisitionSourceIfEmpty sets acquisition_source only when still unset (first-touch attribution).
func (e *Engine) SetAcquisitionSourceIfEmpty(ctx context.Context, customerID, source string) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return nil
	}
	const q = `
		UPDATE customers
		SET acquisition_source = $2, updated_at = NOW()
		WHERE id = $1::uuid AND (acquisition_source IS NULL OR TRIM(acquisition_source) = '')`
	tag, err := e.db.Exec(ctx, q, customerID, source)
	if err != nil {
		return fmt.Errorf("lead: set acquisition_source: %w", err)
	}
	if tag.RowsAffected() > 0 {
		log.Printf("[lead] acquisition_source=%q for customer %s", source, customerID)
	}
	return nil
}

// CustomerAcquisitionSource returns stored campaign / touchpoint tag, if any.
func (e *Engine) CustomerAcquisitionSource(ctx context.Context, customerID string) (string, error) {
	const q = `SELECT COALESCE(TRIM(acquisition_source), '') FROM customers WHERE id = $1::uuid`
	var s string
	if err := e.db.QueryRow(ctx, q, customerID).Scan(&s); err != nil {
		return "", fmt.Errorf("lead: acquisition_source: %w", err)
	}
	return s, nil
}

// LatestSignalInsight is the most recent lead_signals row for a customer (for dashboard context).
type LatestSignalInsight struct {
	Sentiment      string   `json:"sentiment"`
	SentimentScore *float64 `json:"sentimentScore,omitempty"`
	CreatedAt      string   `json:"createdAt"`
	Stage          string   `json:"stage"`
	Category       string   `json:"category"`
}

// LatestSignalForCustomer returns the newest signal for this customer, or nil if none.
func (e *Engine) LatestSignalForCustomer(ctx context.Context, customerID string) (*LatestSignalInsight, error) {
	const q = `
		SELECT sentiment, sentiment_score, created_at::text, stage, COALESCE(category, '')
		FROM lead_signals
		WHERE customer_id = $1
		ORDER BY created_at DESC
		LIMIT 1`
	var s LatestSignalInsight
	var score sql.NullFloat64
	err := e.db.QueryRow(ctx, q, customerID).Scan(&s.Sentiment, &score, &s.CreatedAt, &s.Stage, &s.Category)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lead: latest signal: %w", err)
	}
	if score.Valid {
		v := score.Float64
		s.SentimentScore = &v
	}
	return &s, nil
}

// AnalyticsSummary returns aggregate dashboard metrics.
func (e *Engine) AnalyticsSummary(ctx context.Context) (*AnalyticsSummary, error) {
	const q = `
		SELECT
			COUNT(DISTINCT c.id) AS total_leads,
			COUNT(DISTINCT c.id) FILTER (WHERE c.created_at >= NOW() - INTERVAL '24 hours') AS leads_today,
			COUNT(*) FILTER (WHERE ls.escalated) * 100.0 / NULLIF(COUNT(*),0) AS escalation_rate
		FROM customers c
		LEFT JOIN lead_signals ls ON ls.customer_id = c.id`

	row := e.db.QueryRow(ctx, q)
	s := &AnalyticsSummary{}
	if err := row.Scan(&s.TotalLeads, &s.LeadsToday, &s.EscalationRate); err != nil {
		return nil, fmt.Errorf("lead: analytics summary: %w", err)
	}
	return s, nil
}

// FunnelBreakdown returns signal counts per intent stage.
func (e *Engine) FunnelBreakdown(ctx context.Context) (map[string]int, error) {
	const q = `SELECT stage, COUNT(*) FROM lead_signals GROUP BY stage`
	rows, err := e.db.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("lead: funnel: %w", err)
	}
	defer rows.Close()

	result := make(map[string]int)
	for rows.Next() {
		var stage string
		var count int
		if err := rows.Scan(&stage, &count); err != nil {
			continue
		}
		result[stage] = count
	}
	return result, nil
}

// LeadRow is the flattened representation returned by ListLeads.
type LeadRow struct {
	CustomerID      string   `json:"customerID"`
	Phone           string   `json:"phone"`
	Name            string   `json:"name"`
	SignalID        string   `json:"signalID"`
	Stage           string   `json:"stage"`
	Category        string   `json:"category"`
	Sentiment       string   `json:"sentiment"`
	Escalated       bool     `json:"escalated"`
	Products        []string `json:"products"`
	SignalCreatedAt string   `json:"signalCreatedAt"`
	SignalCount     int      `json:"signalCount"`
	LastActive         string   `json:"lastActive"`
	HandoffPending     bool     `json:"handoffPending"`
	AcquisitionSource  string   `json:"acquisitionSource,omitempty"` // NFC/QR campaign tag from first message
}

// AnalyticsSummary holds aggregate dashboard metrics.
type AnalyticsSummary struct {
	TotalLeads     int     `json:"totalLeads"`
	LeadsToday     int     `json:"leadsToday"`
	EscalationRate float64 `json:"escalationRate"`
}
