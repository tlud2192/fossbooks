-- Sale-based inventory decrements and COGS posting bookkeeping.
-- Safe to re-apply: every object and seed is guarded.

INSERT INTO accounts (code, name, type)
VALUES ('5000', 'Cost of Goods Sold', 'expense')
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS sale_cogs_postings (
  doc_type TEXT NOT NULL CHECK (doc_type IN ('invoice','sales_receipt')),
  doc_id BIGINT NOT NULL,
  line_id BIGINT NOT NULL,
  item_id BIGINT NOT NULL,
  quantity NUMERIC(12,2) NOT NULL DEFAULT 0,
  unit_cost NUMERIC(12,2) NOT NULL DEFAULT 0,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  inventory_transaction_id BIGINT REFERENCES inventory_transactions(id) ON DELETE SET NULL,
  journal_entry_id BIGINT REFERENCES journal_entries(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (doc_type, doc_id, line_id)
);

CREATE INDEX IF NOT EXISTS idx_sale_cogs_postings_doc ON sale_cogs_postings (doc_type, doc_id);
