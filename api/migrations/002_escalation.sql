-- Per-conversation AI pause when escalated to human; Groq sentiment score on signals

ALTER TABLE conversations
  ADD COLUMN IF NOT EXISTS ai_paused BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE lead_signals
  ADD COLUMN IF NOT EXISTS sentiment_score REAL;
