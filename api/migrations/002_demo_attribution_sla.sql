-- NFC/QR campaign tags + agent first-response SLA (demo / leadership metrics)

ALTER TABLE customers
    ADD COLUMN IF NOT EXISTS acquisition_source TEXT;

COMMENT ON COLUMN customers.acquisition_source IS 'Set from first inbound, e.g. [NFC-Chicago] or DEFAULT_ACQUISITION_SOURCE env';

ALTER TABLE handoffs
    ADD COLUMN IF NOT EXISTS first_agent_reply_at TIMESTAMPTZ;

COMMENT ON COLUMN handoffs.first_agent_reply_at IS 'First dashboard/Linq agent reply to this handoff (SLA)';
