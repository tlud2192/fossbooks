-- Full-schema migration. All statements are idempotent so this file can be
-- applied to databases created by the docker initdb hook as well as fresh ones.

ALTER TABLE accounts ADD COLUMN IF NOT EXISTS parent_id BIGINT REFERENCES accounts(id);
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS active BOOLEAN NOT NULL DEFAULT true;

ALTER TABLE customers ADD COLUMN IF NOT EXISTS company_name TEXT NOT NULL DEFAULT '';
ALTER TABLE customers ADD COLUMN IF NOT EXISTS address TEXT NOT NULL DEFAULT '';
ALTER TABLE customers ADD COLUMN IF NOT EXISTS city TEXT NOT NULL DEFAULT '';
ALTER TABLE customers ADD COLUMN IF NOT EXISTS state TEXT NOT NULL DEFAULT '';
ALTER TABLE customers ADD COLUMN IF NOT EXISTS zip TEXT NOT NULL DEFAULT '';
ALTER TABLE customers ADD COLUMN IF NOT EXISTS balance NUMERIC(12,2) NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS vendors (
  id BIGSERIAL PRIMARY KEY,
  name TEXT NOT NULL,
  company_name TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  phone TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '',
  city TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT '',
  zip TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS items (
  id BIGSERIAL PRIMARY KEY,
  name TEXT NOT NULL,
  type TEXT NOT NULL CHECK (type IN ('service','product')),
  description TEXT NOT NULL DEFAULT '',
  price NUMERIC(12,2) NOT NULL DEFAULT 0,
  income_account_id BIGINT REFERENCES accounts(id),
  active BOOLEAN NOT NULL DEFAULT true,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE invoices ADD COLUMN IF NOT EXISTS memo TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS amount_paid NUMERIC(12,2) NOT NULL DEFAULT 0;

ALTER TABLE invoice_items ADD COLUMN IF NOT EXISTS item_id BIGINT REFERENCES items(id);

ALTER TABLE expenses ADD COLUMN IF NOT EXISTS vendor_id BIGINT REFERENCES vendors(id);
ALTER TABLE expenses ADD COLUMN IF NOT EXISTS payment_method TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS payments (
  id BIGSERIAL PRIMARY KEY,
  customer_id BIGINT NOT NULL REFERENCES customers(id),
  invoice_id BIGINT NOT NULL REFERENCES invoices(id),
  date DATE NOT NULL,
  amount NUMERIC(12,2) NOT NULL,
  method TEXT NOT NULL DEFAULT '',
  memo TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS bank_accounts (
  id BIGSERIAL PRIMARY KEY,
  name TEXT NOT NULL,
  account_number TEXT NOT NULL DEFAULT '',
  bank_name TEXT NOT NULL DEFAULT '',
  type TEXT NOT NULL DEFAULT 'checking',
  opening_balance NUMERIC(12,2) NOT NULL DEFAULT 0,
  cash_account_id BIGINT REFERENCES accounts(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS bank_transactions (
  id BIGSERIAL PRIMARY KEY,
  bank_account_id BIGINT NOT NULL REFERENCES bank_accounts(id) ON DELETE CASCADE,
  date DATE NOT NULL,
  type TEXT NOT NULL CHECK (type IN ('deposit','check','transfer','adjustment')),
  payee TEXT NOT NULL DEFAULT '',
  memo TEXT NOT NULL DEFAULT '',
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  account_id BIGINT REFERENCES accounts(id),
  cleared BOOLEAN NOT NULL DEFAULT false,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS company (
  id BIGINT PRIMARY KEY,
  name TEXT NOT NULL,
  address TEXT NOT NULL DEFAULT '',
  city TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT '',
  zip TEXT NOT NULL DEFAULT '',
  phone TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  fiscal_year_start TEXT NOT NULL DEFAULT '01-01',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO company (id, name, fiscal_year_start)
VALUES (1, 'Sample Company, Inc.', '01-01')
ON CONFLICT (id) DO NOTHING;

-- Demo data. Every insert is guarded so repeated application never duplicates rows.
INSERT INTO vendors (name, company_name, email, phone)
SELECT 'Acme Supplies', 'Acme Supplies Inc.', 'billing@acme.example', '555-0101'
WHERE NOT EXISTS (SELECT 1 FROM vendors WHERE name = 'Acme Supplies');

INSERT INTO vendors (name, company_name, email, phone)
SELECT 'Office Depot', 'Office Depot LLC', 'orders@officedepot.example', '555-0102'
WHERE NOT EXISTS (SELECT 1 FROM vendors WHERE name = 'Office Depot');

INSERT INTO items (name, type, description, price, income_account_id)
SELECT 'Service', 'service', 'General service', 75,
       (SELECT id FROM accounts WHERE type = 'income' ORDER BY id LIMIT 1)
WHERE NOT EXISTS (SELECT 1 FROM items WHERE name = 'Service');

INSERT INTO items (name, type, description, price, income_account_id)
SELECT 'Consulting', 'service', 'Consulting hours', 120,
       (SELECT id FROM accounts WHERE type = 'income' ORDER BY id LIMIT 1)
WHERE NOT EXISTS (SELECT 1 FROM items WHERE name = 'Consulting');

INSERT INTO bank_accounts (name, account_number, bank_name, type, opening_balance, cash_account_id)
SELECT 'Checking', '000123456789', 'Demo Bank', 'checking', 5000,
       (SELECT id FROM accounts WHERE code = '1000' ORDER BY id LIMIT 1)
WHERE NOT EXISTS (SELECT 1 FROM bank_accounts WHERE name = 'Checking');

INSERT INTO bank_transactions (bank_account_id, date, type, payee, memo, amount, account_id, cleared)
SELECT ba.id, (CURRENT_DATE - INTERVAL '20 days')::date, 'deposit', 'Client Deposit', 'seed deposit', 1000, ba.cash_account_id, true
FROM bank_accounts ba
WHERE ba.name = 'Checking'
  AND NOT EXISTS (SELECT 1 FROM bank_transactions WHERE memo = 'seed deposit');

INSERT INTO bank_transactions (bank_account_id, date, type, payee, memo, amount, account_id, cleared)
SELECT ba.id, (CURRENT_DATE - INTERVAL '14 days')::date, 'check', 'Acme Supplies', 'seed check', 150, ba.cash_account_id, true
FROM bank_accounts ba
WHERE ba.name = 'Checking'
  AND NOT EXISTS (SELECT 1 FROM bank_transactions WHERE memo = 'seed check');

INSERT INTO bank_transactions (bank_account_id, date, type, payee, memo, amount, account_id, cleared)
SELECT ba.id, (CURRENT_DATE - INTERVAL '7 days')::date, 'adjustment', 'Bank Fee', 'seed adjustment', 25, ba.cash_account_id, false
FROM bank_accounts ba
WHERE ba.name = 'Checking'
  AND NOT EXISTS (SELECT 1 FROM bank_transactions WHERE memo = 'seed adjustment');

INSERT INTO expenses (account_id, vendor_id, vendor, description, amount, expense_date, payment_method)
SELECT (SELECT id FROM accounts WHERE code = '6000' ORDER BY id LIMIT 1),
       (SELECT id FROM vendors WHERE name = 'Office Depot' ORDER BY id LIMIT 1),
       'Office Depot', 'Office supplies', 85.50, (CURRENT_DATE - INTERVAL '12 days')::date, 'check'
WHERE NOT EXISTS (SELECT 1 FROM expenses);

INSERT INTO invoices (customer_id, issue_date, due_date, status, memo, total, amount_paid)
SELECT c.id, (CURRENT_DATE - INTERVAL '15 days')::date, (CURRENT_DATE + INTERVAL '15 days')::date, 'sent', 'seed invoice', 250, 0
FROM customers c
WHERE NOT EXISTS (SELECT 1 FROM invoices)
ORDER BY c.id
LIMIT 1;

INSERT INTO invoice_items (invoice_id, description, quantity, unit_price, amount)
SELECT i.id, 'Consulting', 2, 125, 250
FROM invoices i
WHERE i.memo = 'seed invoice'
  AND NOT EXISTS (SELECT 1 FROM invoice_items ii WHERE ii.invoice_id = i.id);
