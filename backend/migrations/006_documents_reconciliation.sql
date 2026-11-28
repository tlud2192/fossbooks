-- Attachments and bank reconciliation. Every statement is idempotent: tables
-- and columns use IF NOT EXISTS so a repeated apply never duplicates data.

-- ---------- Attachments ----------

CREATE TABLE IF NOT EXISTS attachments (
  id BIGSERIAL PRIMARY KEY,
  entity_type TEXT NOT NULL,
  entity_id BIGINT NOT NULL,
  file_name TEXT NOT NULL DEFAULT '',
  content_type TEXT NOT NULL DEFAULT '',
  size_bytes BIGINT NOT NULL DEFAULT 0,
  content BYTEA NOT NULL,
  uploaded_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_attachments_entity ON attachments (entity_type, entity_id);

-- ---------- Bank reconciliation ----------

CREATE TABLE IF NOT EXISTS bank_reconciliations (
  id BIGSERIAL PRIMARY KEY,
  bank_account_id BIGINT NOT NULL REFERENCES bank_accounts(id),
  statement_date DATE NOT NULL,
  ending_balance NUMERIC(12,2) NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','completed')),
  notes TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE bank_transactions ADD COLUMN IF NOT EXISTS reconciliation_id BIGINT
  REFERENCES bank_reconciliations(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_bank_reconciliations_account_date
  ON bank_reconciliations (bank_account_id, statement_date);
CREATE INDEX IF NOT EXISTS idx_bank_transactions_reconciliation_id
  ON bank_transactions (reconciliation_id);
