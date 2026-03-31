-- migrations/001_init.sql
-- FitLoop Concierge+ initial schema

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Customers: one row per unique phone number
CREATE TABLE IF NOT EXISTS customers (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone            TEXT UNIQUE NOT NULL,
    name             TEXT,
    size_prefs       JSONB DEFAULT '{}'::JSONB,
    style_profile    JSONB DEFAULT '{}'::JSONB,
    purchase_history JSONB DEFAULT '[]'::JSONB,
    current_signals  TEXT,
    created_at       TIMESTAMPTZ DEFAULT NOW(),
    updated_at       TIMESTAMPTZ DEFAULT NOW()
);

-- Conversations: one per customer, thread stored as JSONB array
CREATE TABLE IF NOT EXISTS conversations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID REFERENCES customers(id) ON DELETE CASCADE,
    thread      JSONB DEFAULT '[]'::JSONB,   -- [{role, content, ts}, ...]
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_conversations_customer ON conversations(customer_id);

-- Lead signals: one row per inbound message classified
CREATE TABLE IF NOT EXISTS lead_signals (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID REFERENCES customers(id) ON DELETE CASCADE,
    stage       TEXT NOT NULL,
    category    TEXT,
    sentiment   TEXT,
    products    TEXT[],
    escalated   BOOLEAN DEFAULT FALSE,
    raw_text    TEXT,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_lead_signals_customer ON lead_signals(customer_id);
CREATE INDEX IF NOT EXISTS idx_lead_signals_stage ON lead_signals(stage);
CREATE INDEX IF NOT EXISTS idx_lead_signals_created ON lead_signals(created_at DESC);

-- Follow-up queue: Redis is the primary scheduler; this table tracks sent status
CREATE TABLE IF NOT EXISTS follow_up_queue (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id  UUID REFERENCES customers(id) ON DELETE CASCADE,
    scheduled_at TIMESTAMPTZ NOT NULL,
    message      TEXT NOT NULL,
    sent         BOOLEAN DEFAULT FALSE,
    created_at   TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_follow_up_queue_scheduled
    ON follow_up_queue(scheduled_at) WHERE sent = FALSE;

-- Handoffs: tracks escalation events and their resolution status
CREATE TABLE IF NOT EXISTS handoffs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID REFERENCES customers(id) ON DELETE CASCADE,
    trigger     TEXT,
    resolved    BOOLEAN DEFAULT FALSE,
    agent_id    TEXT,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_handoffs_customer ON handoffs(customer_id);
CREATE INDEX IF NOT EXISTS idx_handoffs_resolved ON handoffs(resolved) WHERE resolved = FALSE;
