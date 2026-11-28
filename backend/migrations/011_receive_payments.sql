-- Receive Payments: a customer payment header with multiple invoice applications.
-- Legacy `payments` rows stay as-is so existing endpoints and ledger rows keep working.
-- Every statement is idempotent.

CREATE TABLE IF NOT EXISTS customer_payments (
  id BIGSERIAL PRIMARY KEY,
  customer_id BIGINT NOT NULL REFERENCES customers(id),
  txn_date DATE NOT NULL,
  amount NUMERIC(12,2) NOT NULL CHECK (amount > 0),
  method TEXT NOT NULL DEFAULT '',
  memo TEXT NOT NULL DEFAULT '',
  voided BOOLEAN NOT NULL DEFAULT false,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS payment_applications (
  id BIGSERIAL PRIMARY KEY,
  payment_id BIGINT NOT NULL REFERENCES customer_payments(id) ON DELETE CASCADE,
  invoice_id BIGINT NOT NULL REFERENCES invoices(id) ON DELETE RESTRICT,
  amount NUMERIC(12,2) NOT NULL CHECK (amount > 0),
  applied_date DATE NOT NULL DEFAULT CURRENT_DATE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (payment_id, invoice_id)
);

CREATE INDEX IF NOT EXISTS idx_customer_payments_customer_date
  ON customer_payments (customer_id, txn_date);
CREATE INDEX IF NOT EXISTS idx_payment_applications_payment
  ON payment_applications (payment_id);
CREATE INDEX IF NOT EXISTS idx_payment_applications_invoice
  ON payment_applications (invoice_id);
