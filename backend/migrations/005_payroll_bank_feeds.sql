-- Payroll and bank feeds. As with the earlier migrations every statement is
-- idempotent: tables/columns use IF NOT EXISTS and demo rows are guarded by
-- NOT EXISTS so a repeated apply never duplicates data.

-- ---------- Payroll ----------

CREATE TABLE IF NOT EXISTS payroll_employees (
  id BIGSERIAL PRIMARY KEY,
  employee_number TEXT NOT NULL DEFAULT '',
  full_name TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  phone TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '',
  pay_type TEXT NOT NULL DEFAULT 'salary' CHECK (pay_type IN ('salary','hourly')),
  rate NUMERIC(12,2) NOT NULL DEFAULT 0,
  pay_frequency TEXT NOT NULL DEFAULT 'biweekly'
    CHECK (pay_frequency IN ('weekly','biweekly','semimonthly','monthly')),
  hire_date DATE NOT NULL DEFAULT CURRENT_DATE,
  active BOOLEAN NOT NULL DEFAULT true,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Single-row settings table (id=1), matching the company settings convention.
CREATE TABLE IF NOT EXISTS payroll_settings (
  id BIGINT PRIMARY KEY CHECK (id = 1),
  federal_rate NUMERIC(8,4) NOT NULL DEFAULT 0,
  state_rate NUMERIC(8,4) NOT NULL DEFAULT 0,
  social_security_rate NUMERIC(8,4) NOT NULL DEFAULT 0,
  medicare_rate NUMERIC(8,4) NOT NULL DEFAULT 0,
  additional_withholding NUMERIC(12,2) NOT NULL DEFAULT 0,
  liability_account_id BIGINT REFERENCES accounts(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS paychecks (
  id BIGSERIAL PRIMARY KEY,
  employee_id BIGINT NOT NULL REFERENCES payroll_employees(id),
  pay_period_start DATE NOT NULL,
  pay_period_end DATE NOT NULL,
  check_date DATE NOT NULL DEFAULT CURRENT_DATE,
  number TEXT NOT NULL DEFAULT '',
  gross NUMERIC(12,2) NOT NULL DEFAULT 0,
  taxes NUMERIC(12,2) NOT NULL DEFAULT 0,
  deductions NUMERIC(12,2) NOT NULL DEFAULT 0,
  net NUMERIC(12,2) NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','paid')),
  memo TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS paycheck_lines (
  id BIGSERIAL PRIMARY KEY,
  paycheck_id BIGINT NOT NULL REFERENCES paychecks(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('earning','tax','deduction')),
  name TEXT NOT NULL DEFAULT '',
  hours NUMERIC(12,2) NOT NULL DEFAULT 0,
  rate NUMERIC(12,2) NOT NULL DEFAULT 0,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  liability_account_id BIGINT REFERENCES accounts(id)
);

-- Existing time entry handlers keep working: both columns are nullable and
-- default to NULL, while payroll marks entries it has already consumed.
ALTER TABLE time_entries ADD COLUMN IF NOT EXISTS employee_id BIGINT REFERENCES payroll_employees(id);
ALTER TABLE time_entries ADD COLUMN IF NOT EXISTS payroll_paycheck_id BIGINT REFERENCES paychecks(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_paychecks_employee_date ON paychecks (employee_id, check_date);
CREATE INDEX IF NOT EXISTS idx_paycheck_lines_paycheck ON paycheck_lines (paycheck_id);
CREATE INDEX IF NOT EXISTS idx_time_entries_employee_id ON time_entries (employee_id, date);
CREATE INDEX IF NOT EXISTS idx_time_entries_payroll_paycheck ON time_entries (payroll_paycheck_id);

-- ---------- Bank feeds ----------

CREATE TABLE IF NOT EXISTS bank_feeds (
  id BIGSERIAL PRIMARY KEY,
  name TEXT NOT NULL DEFAULT '',
  institution TEXT NOT NULL DEFAULT '',
  bank_account_id BIGINT REFERENCES bank_accounts(id) ON DELETE SET NULL,
  account_mask TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'connected' CHECK (status IN ('connected','disconnected')),
  last_sync_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS bank_feed_transactions (
  id BIGSERIAL PRIMARY KEY,
  bank_feed_id BIGINT NOT NULL REFERENCES bank_feeds(id) ON DELETE CASCADE,
  external_id TEXT NOT NULL DEFAULT '',
  date DATE NOT NULL,
  payee TEXT NOT NULL DEFAULT '',
  memo TEXT NOT NULL DEFAULT '',
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  type TEXT NOT NULL DEFAULT 'check' CHECK (type IN ('deposit','check','transfer','adjustment')),
  status TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new','added','matched','ignored')),
  bank_transaction_id BIGINT REFERENCES bank_transactions(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (bank_feed_id, external_id)
);

CREATE INDEX IF NOT EXISTS idx_bank_feed_transactions_feed ON bank_feed_transactions (bank_feed_id, date);
CREATE INDEX IF NOT EXISTS idx_bank_feed_transactions_status ON bank_feed_transactions (status);

-- ---------- Idempotent demo data ----------

INSERT INTO payroll_settings (id, federal_rate, state_rate, social_security_rate,
                              medicare_rate, additional_withholding, liability_account_id)
SELECT 1, 0.10, 0.03, 0.062, 0.0145, 0,
       (SELECT id FROM accounts WHERE type = 'liability' ORDER BY id LIMIT 1)
WHERE NOT EXISTS (SELECT 1 FROM payroll_settings WHERE id = 1);

INSERT INTO payroll_employees (employee_number, full_name, title, email, phone, address,
                               pay_type, rate, pay_frequency, hire_date, active)
SELECT 'EMP-001', 'Jane Doe', 'Bookkeeper', 'jane@demo.example', '555-0101',
       '1 Demo Street', 'salary', 60000, 'biweekly', (CURRENT_DATE - INTERVAL '400 days')::date, true
WHERE NOT EXISTS (SELECT 1 FROM payroll_employees WHERE employee_number = 'EMP-001');

INSERT INTO payroll_employees (employee_number, full_name, title, email, phone, address,
                               pay_type, rate, pay_frequency, hire_date, active)
SELECT 'EMP-002', 'John Smith', 'Office Assistant', 'john@demo.example', '555-0102',
       '2 Demo Street', 'hourly', 25, 'weekly', (CURRENT_DATE - INTERVAL '200 days')::date, true
WHERE NOT EXISTS (SELECT 1 FROM payroll_employees WHERE employee_number = 'EMP-002');

-- A paid check and a draft check so both the list and the reports have data.
INSERT INTO paychecks (employee_id, pay_period_start, pay_period_end, check_date, number,
                       gross, taxes, deductions, net, status, memo)
SELECT e.id, (CURRENT_DATE - INTERVAL '25 days')::date, (CURRENT_DATE - INTERVAL '12 days')::date,
       (CURRENT_DATE - INTERVAL '10 days')::date, 'SEED-PR-1',
       2307.69, 476.54, 80, 1751.15, 'paid', 'seed paycheck 1'
FROM payroll_employees e
WHERE e.employee_number = 'EMP-001'
  AND NOT EXISTS (SELECT 1 FROM paychecks WHERE number = 'SEED-PR-1');

INSERT INTO paycheck_lines (paycheck_id, kind, name, hours, rate, amount, liability_account_id)
SELECT p.id, 'earning', 'Regular Pay', 80, 28.8461, 2307.69, NULL
FROM paychecks p
WHERE p.number = 'SEED-PR-1'
  AND NOT EXISTS (SELECT 1 FROM paycheck_lines l WHERE l.paycheck_id = p.id AND l.name = 'Regular Pay');

INSERT INTO paycheck_lines (paycheck_id, kind, name, hours, rate, amount, liability_account_id)
SELECT p.id, 'tax', name, 0, 0, amount, NULL
FROM paychecks p
CROSS JOIN (VALUES ('Federal Withholding', 230.77), ('State Withholding', 69.23),
                   ('Social Security', 143.08), ('Medicare', 33.46)) AS t(name, amount)
WHERE p.number = 'SEED-PR-1'
  AND NOT EXISTS (SELECT 1 FROM paycheck_lines l WHERE l.paycheck_id = p.id AND l.kind = 'tax');

INSERT INTO paycheck_lines (paycheck_id, kind, name, hours, rate, amount, liability_account_id)
SELECT p.id, 'deduction', 'Health Insurance', 0, 0, 80, NULL
FROM paychecks p
WHERE p.number = 'SEED-PR-1'
  AND NOT EXISTS (SELECT 1 FROM paycheck_lines l WHERE l.paycheck_id = p.id AND l.kind = 'deduction');

INSERT INTO paychecks (employee_id, pay_period_start, pay_period_end, check_date, number,
                       gross, taxes, deductions, net, status, memo)
SELECT e.id, (CURRENT_DATE - INTERVAL '12 days')::date, (CURRENT_DATE - INTERVAL '5 days')::date,
       (CURRENT_DATE - INTERVAL '3 days')::date, 'SEED-PR-2',
       1200, 247.80, 0, 952.20, 'draft', 'seed paycheck 2'
FROM payroll_employees e
WHERE e.employee_number = 'EMP-002'
  AND NOT EXISTS (SELECT 1 FROM paychecks WHERE number = 'SEED-PR-2');

INSERT INTO paycheck_lines (paycheck_id, kind, name, hours, rate, amount, liability_account_id)
SELECT p.id, 'earning', 'Regular Pay', 48, 25, 1200, NULL
FROM paychecks p
WHERE p.number = 'SEED-PR-2'
  AND NOT EXISTS (SELECT 1 FROM paycheck_lines l WHERE l.paycheck_id = p.id AND l.name = 'Regular Pay');

INSERT INTO paycheck_lines (paycheck_id, kind, name, hours, rate, amount, liability_account_id)
SELECT p.id, 'tax', name, 0, 0, amount, NULL
FROM paychecks p
CROSS JOIN (VALUES ('Federal Withholding', 120), ('State Withholding', 36),
                   ('Social Security', 74.40), ('Medicare', 17.40)) AS t(name, amount)
WHERE p.number = 'SEED-PR-2'
  AND NOT EXISTS (SELECT 1 FROM paycheck_lines l WHERE l.paycheck_id = p.id AND l.kind = 'tax');

-- Link the time entries seeded by 003_modules.sql to the demo employees, and
-- add in-range entries so "create paycheck from time" has something to use.
UPDATE time_entries SET employee_id = (SELECT id FROM payroll_employees WHERE employee_number = 'EMP-001')
WHERE employee = 'Jane Doe' AND employee_id IS NULL;

UPDATE time_entries SET employee_id = (SELECT id FROM payroll_employees WHERE employee_number = 'EMP-002')
WHERE employee = 'John Smith' AND employee_id IS NULL;

INSERT INTO time_entries (customer_id, item_id, employee, employee_id, date, hours, rate,
                          billable, invoiced, description)
SELECT c.id, (SELECT id FROM items WHERE name = 'Consulting' ORDER BY id LIMIT 1),
       'Jane Doe', (SELECT id FROM payroll_employees WHERE employee_number = 'EMP-001'),
       (CURRENT_DATE - INTERVAL '2 days')::date, 4, 75, true, false, 'seed payroll time 1'
FROM customers c
WHERE c.name = 'Demo Customer'
  AND NOT EXISTS (SELECT 1 FROM time_entries WHERE description = 'seed payroll time 1');

INSERT INTO time_entries (customer_id, item_id, employee, employee_id, date, hours, rate,
                          billable, invoiced, description)
SELECT c.id, (SELECT id FROM items WHERE name = 'Service' ORDER BY id LIMIT 1),
       'John Smith', (SELECT id FROM payroll_employees WHERE employee_number = 'EMP-002'),
       (CURRENT_DATE - INTERVAL '1 days')::date, 6, 25, true, false, 'seed payroll time 2'
FROM customers c
WHERE c.name = 'Demo Customer'
  AND NOT EXISTS (SELECT 1 FROM time_entries WHERE description = 'seed payroll time 2');

-- One connection and a couple of staged downloads if a bank account exists.
INSERT INTO bank_feeds (name, institution, bank_account_id, account_mask, status)
SELECT 'Demo Bank Feed', 'Demo Bank', (SELECT id FROM bank_accounts ORDER BY id LIMIT 1),
       '6789', 'connected'
WHERE EXISTS (SELECT 1 FROM bank_accounts)
  AND NOT EXISTS (SELECT 1 FROM bank_feeds WHERE name = 'Demo Bank Feed');

INSERT INTO bank_feed_transactions (bank_feed_id, external_id, date, payee, memo, amount, type, status)
SELECT bf.id, 'seed-feed-1', (CURRENT_DATE - INTERVAL '6 days')::date,
       'Office Depot', 'seed feed purchase', 85.50, 'check', 'new'
FROM bank_feeds bf
WHERE bf.name = 'Demo Bank Feed'
  AND NOT EXISTS (SELECT 1 FROM bank_feed_transactions WHERE external_id = 'seed-feed-1');

INSERT INTO bank_feed_transactions (bank_feed_id, external_id, date, payee, memo, amount, type, status)
SELECT bf.id, 'seed-feed-2', (CURRENT_DATE - INTERVAL '2 days')::date,
       'Client Deposit', 'seed feed deposit', 1200, 'deposit', 'new'
FROM bank_feeds bf
WHERE bf.name = 'Demo Bank Feed'
  AND NOT EXISTS (SELECT 1 FROM bank_feed_transactions WHERE external_id = 'seed-feed-2');
