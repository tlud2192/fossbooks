-- Core transaction screens: sales receipts, credit memos and journal entries.
-- Every object and seed is guarded so the migration is safe to re-apply.

CREATE TABLE IF NOT EXISTS sales_receipts (
  id BIGSERIAL PRIMARY KEY,
  customer_id BIGINT NOT NULL REFERENCES customers(id),
  txn_date DATE NOT NULL,
  number TEXT NOT NULL DEFAULT '',
  payment_method TEXT NOT NULL DEFAULT '',
  deposit_to_account_id BIGINT REFERENCES bank_accounts(id),
  bank_transaction_id BIGINT REFERENCES bank_transactions(id) ON DELETE SET NULL,
  tax_code_id BIGINT REFERENCES tax_codes(id),
  memo TEXT NOT NULL DEFAULT '',
  subtotal NUMERIC(12,2) NOT NULL DEFAULT 0,
  tax_amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  total NUMERIC(12,2) NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- These ALTERs keep the migration idempotent if an older partial schema exists.
ALTER TABLE sales_receipts ADD COLUMN IF NOT EXISTS bank_transaction_id BIGINT REFERENCES bank_transactions(id) ON DELETE SET NULL;
ALTER TABLE sales_receipts ADD COLUMN IF NOT EXISTS tax_code_id BIGINT REFERENCES tax_codes(id);

CREATE TABLE IF NOT EXISTS sales_receipt_lines (
  id BIGSERIAL PRIMARY KEY,
  sales_receipt_id BIGINT NOT NULL REFERENCES sales_receipts(id) ON DELETE CASCADE,
  item_id BIGINT REFERENCES items(id),
  description TEXT NOT NULL DEFAULT '',
  quantity NUMERIC(12,2) NOT NULL DEFAULT 0,
  rate NUMERIC(12,2) NOT NULL DEFAULT 0,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  tax_code_id BIGINT REFERENCES tax_codes(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS credit_memos (
  id BIGSERIAL PRIMARY KEY,
  customer_id BIGINT NOT NULL REFERENCES customers(id),
  txn_date DATE NOT NULL,
  number TEXT NOT NULL DEFAULT '',
  tax_code_id BIGINT REFERENCES tax_codes(id),
  memo TEXT NOT NULL DEFAULT '',
  subtotal NUMERIC(12,2) NOT NULL DEFAULT 0,
  tax_amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  total NUMERIC(12,2) NOT NULL DEFAULT 0,
  applied_amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE credit_memos ADD COLUMN IF NOT EXISTS tax_code_id BIGINT REFERENCES tax_codes(id);

CREATE TABLE IF NOT EXISTS credit_memo_lines (
  id BIGSERIAL PRIMARY KEY,
  credit_memo_id BIGINT NOT NULL REFERENCES credit_memos(id) ON DELETE CASCADE,
  item_id BIGINT REFERENCES items(id),
  description TEXT NOT NULL DEFAULT '',
  quantity NUMERIC(12,2) NOT NULL DEFAULT 0,
  rate NUMERIC(12,2) NOT NULL DEFAULT 0,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  tax_code_id BIGINT REFERENCES tax_codes(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS credit_memo_applications (
  id BIGSERIAL PRIMARY KEY,
  credit_memo_id BIGINT NOT NULL REFERENCES credit_memos(id) ON DELETE CASCADE,
  invoice_id BIGINT NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  applied_date DATE NOT NULL DEFAULT CURRENT_DATE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS journal_entries (
  id BIGSERIAL PRIMARY KEY,
  txn_date DATE NOT NULL,
  number TEXT NOT NULL DEFAULT '',
  memo TEXT NOT NULL DEFAULT '',
  total NUMERIC(12,2) NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS journal_entry_lines (
  id BIGSERIAL PRIMARY KEY,
  journal_entry_id BIGINT NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
  account_id BIGINT NOT NULL REFERENCES accounts(id),
  debit NUMERIC(12,2) NOT NULL DEFAULT 0,
  credit NUMERIC(12,2) NOT NULL DEFAULT 0,
  memo TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_sales_receipts_customer_date ON sales_receipts (customer_id, txn_date);
CREATE INDEX IF NOT EXISTS idx_sales_receipts_txn_date ON sales_receipts (txn_date);
CREATE INDEX IF NOT EXISTS idx_sales_receipt_lines_parent ON sales_receipt_lines (sales_receipt_id);
CREATE INDEX IF NOT EXISTS idx_credit_memos_customer_date ON credit_memos (customer_id, txn_date);
CREATE INDEX IF NOT EXISTS idx_credit_memos_txn_date ON credit_memos (txn_date);
CREATE INDEX IF NOT EXISTS idx_credit_memo_lines_parent ON credit_memo_lines (credit_memo_id);
CREATE INDEX IF NOT EXISTS idx_credit_memo_applications_memo ON credit_memo_applications (credit_memo_id);
CREATE INDEX IF NOT EXISTS idx_credit_memo_applications_invoice ON credit_memo_applications (invoice_id);
CREATE INDEX IF NOT EXISTS idx_journal_entries_txn_date ON journal_entries (txn_date);
CREATE INDEX IF NOT EXISTS idx_journal_entry_lines_parent ON journal_entry_lines (journal_entry_id);
CREATE INDEX IF NOT EXISTS idx_journal_entry_lines_account ON journal_entry_lines (account_id);

-- ---------- Idempotent demo data ----------
-- Totals are computed from the same line amounts used by the handlers.

INSERT INTO sales_receipts (customer_id, txn_date, number, payment_method, memo,
                            subtotal, tax_amount, total, tax_code_id)
SELECT c.id, (CURRENT_DATE - INTERVAL '18 days')::date, 'SR-SEED-001', 'cash',
       'seed sales receipt', 100,
       ROUND(100 * COALESCE(tc.rate, 0), 2),
       100 + ROUND(100 * COALESCE(tc.rate, 0), 2), tc.id
FROM customers c
LEFT JOIN tax_codes tc ON tc.name = 'Sales Tax'
WHERE c.name = 'Demo Customer'
  AND NOT EXISTS (SELECT 1 FROM sales_receipts WHERE number = 'SR-SEED-001')
ORDER BY c.id
LIMIT 1;

INSERT INTO sales_receipt_lines (sales_receipt_id, item_id, description, quantity, rate,
                                 amount, tax_code_id)
SELECT sr.id, (SELECT id FROM items WHERE name = 'Consulting' ORDER BY id LIMIT 1),
       'Consulting', 1, 100, 100, sr.tax_code_id
FROM sales_receipts sr
WHERE sr.number = 'SR-SEED-001'
  AND NOT EXISTS (SELECT 1 FROM sales_receipt_lines sl WHERE sl.sales_receipt_id = sr.id);

INSERT INTO credit_memos (customer_id, txn_date, number, memo, subtotal,
                          tax_amount, total, applied_amount)
SELECT c.id, (CURRENT_DATE - INTERVAL '9 days')::date, 'CM-SEED-001',
       'seed credit memo', 50, 0, 50, 0
FROM customers c
WHERE c.name = 'Demo Customer'
  AND NOT EXISTS (SELECT 1 FROM credit_memos WHERE number = 'CM-SEED-001')
ORDER BY c.id
LIMIT 1;

INSERT INTO credit_memo_lines (credit_memo_id, item_id, description, quantity, rate, amount)
SELECT cm.id, (SELECT id FROM items WHERE name = 'Service' ORDER BY id LIMIT 1),
       'Service credit', 1, 50, 50
FROM credit_memos cm
WHERE cm.number = 'CM-SEED-001'
  AND NOT EXISTS (SELECT 1 FROM credit_memo_lines cml WHERE cml.credit_memo_id = cm.id);

INSERT INTO journal_entries (txn_date, number, memo, total)
SELECT (CURRENT_DATE - INTERVAL '4 days')::date, 'JE-SEED-001', 'seed journal entry', 100
WHERE NOT EXISTS (SELECT 1 FROM journal_entries WHERE number = 'JE-SEED-001');

INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, memo)
SELECT je.id, (SELECT id FROM accounts WHERE code = '1000' ORDER BY id LIMIT 1),
       100, 0, 'seed journal debit'
FROM journal_entries je
WHERE je.number = 'JE-SEED-001'
  AND NOT EXISTS (
    SELECT 1 FROM journal_entry_lines jel
    WHERE jel.journal_entry_id = je.id AND jel.memo = 'seed journal debit'
  );

INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, memo)
SELECT je.id, (SELECT id FROM accounts WHERE code = '4000' ORDER BY id LIMIT 1),
       0, 100, 'seed journal credit'
FROM journal_entries je
WHERE je.number = 'JE-SEED-001'
  AND NOT EXISTS (
    SELECT 1 FROM journal_entry_lines jel
    WHERE jel.journal_entry_id = je.id AND jel.memo = 'seed journal credit'
  );
