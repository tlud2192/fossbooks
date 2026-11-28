-- Pay Sales Tax and Vendor Credits. Every statement is idempotent so this
-- migration is safe to apply to existing databases and fresh installs.

-- Liability account used when a sales tax payment is written as a check.
INSERT INTO accounts (code, name, type)
SELECT '2100', 'Sales Tax Payable', 'liability'
WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE code = '2100');

CREATE TABLE IF NOT EXISTS sales_tax_payments (
  id BIGSERIAL PRIMARY KEY,
  tax_code_id BIGINT NOT NULL REFERENCES tax_codes(id),
  payment_date DATE NOT NULL,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  method TEXT NOT NULL DEFAULT '',
  check_number TEXT NOT NULL DEFAULT '',
  memo TEXT NOT NULL DEFAULT '',
  bank_transaction_id BIGINT REFERENCES bank_transactions(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_sales_tax_payments_tax_date
  ON sales_tax_payments (tax_code_id, payment_date);

CREATE TABLE IF NOT EXISTS vendor_credits (
  id BIGSERIAL PRIMARY KEY,
  vendor_id BIGINT NOT NULL REFERENCES vendors(id),
  txn_date DATE NOT NULL,
  number TEXT NOT NULL DEFAULT '',
  memo TEXT NOT NULL DEFAULT '',
  subtotal NUMERIC(12,2) NOT NULL DEFAULT 0,
  tax_amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  total NUMERIC(12,2) NOT NULL DEFAULT 0,
  applied_amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_vendor_credits_vendor_date
  ON vendor_credits (vendor_id, txn_date);

CREATE TABLE IF NOT EXISTS vendor_credit_lines (
  id BIGSERIAL PRIMARY KEY,
  vendor_credit_id BIGINT NOT NULL REFERENCES vendor_credits(id) ON DELETE CASCADE,
  item_id BIGINT REFERENCES items(id),
  description TEXT NOT NULL DEFAULT '',
  quantity NUMERIC(12,2) NOT NULL DEFAULT 0,
  rate NUMERIC(12,2) NOT NULL DEFAULT 0,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  expense_account_id BIGINT REFERENCES accounts(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_vendor_credit_lines_parent
  ON vendor_credit_lines (vendor_credit_id);

CREATE TABLE IF NOT EXISTS vendor_credit_applications (
  id BIGSERIAL PRIMARY KEY,
  vendor_credit_id BIGINT NOT NULL REFERENCES vendor_credits(id) ON DELETE CASCADE,
  bill_id BIGINT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  applied_date DATE NOT NULL DEFAULT CURRENT_DATE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_vendor_credit_applications_credit
  ON vendor_credit_applications (vendor_credit_id);
CREATE INDEX IF NOT EXISTS idx_vendor_credit_applications_bill
  ON vendor_credit_applications (bill_id);
