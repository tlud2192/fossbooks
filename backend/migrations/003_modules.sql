-- Extended modules: estimates, purchase orders, bills, inventory, tax codes,
-- time tracking, budgets, recurring templates, users and audit log.
-- Every statement is idempotent: tables/columns use IF NOT EXISTS and every
-- seed row is guarded by NOT EXISTS so repeated application never duplicates.

-- Tax codes are created first because invoices gain a foreign key to them.
CREATE TABLE IF NOT EXISTS tax_codes (
  id BIGSERIAL PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  rate NUMERIC(8,4) NOT NULL DEFAULT 0,
  description TEXT NOT NULL DEFAULT '',
  active BOOLEAN NOT NULL DEFAULT true,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO tax_codes (name, rate, description)
SELECT 'None', 0, 'No tax applied'
WHERE NOT EXISTS (SELECT 1 FROM tax_codes WHERE name = 'None');

INSERT INTO tax_codes (name, rate, description)
SELECT 'Sales Tax', 0.0825, 'Default sales tax'
WHERE NOT EXISTS (SELECT 1 FROM tax_codes WHERE name = 'Sales Tax');

CREATE TABLE IF NOT EXISTS estimates (
  id BIGSERIAL PRIMARY KEY,
  customer_id BIGINT NOT NULL REFERENCES customers(id),
  estimate_date DATE NOT NULL,
  expiration_date DATE NOT NULL,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','sent','accepted','rejected','converted')),
  memo TEXT NOT NULL DEFAULT '',
  message TEXT NOT NULL DEFAULT '',
  total NUMERIC(12,2) NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS estimate_items (
  id BIGSERIAL PRIMARY KEY,
  estimate_id BIGINT NOT NULL REFERENCES estimates(id) ON DELETE CASCADE,
  item_id BIGINT REFERENCES items(id),
  description TEXT NOT NULL DEFAULT '',
  quantity NUMERIC(12,2) NOT NULL DEFAULT 0,
  unit_price NUMERIC(12,2) NOT NULL DEFAULT 0,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS purchase_orders (
  id BIGSERIAL PRIMARY KEY,
  vendor_id BIGINT NOT NULL REFERENCES vendors(id),
  po_date DATE NOT NULL,
  expected_date DATE NOT NULL,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','sent','received','closed')),
  memo TEXT NOT NULL DEFAULT '',
  total NUMERIC(12,2) NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS purchase_order_items (
  id BIGSERIAL PRIMARY KEY,
  purchase_order_id BIGINT NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
  item_id BIGINT REFERENCES items(id),
  description TEXT NOT NULL DEFAULT '',
  quantity NUMERIC(12,2) NOT NULL DEFAULT 0,
  unit_price NUMERIC(12,2) NOT NULL DEFAULT 0,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS bills (
  id BIGSERIAL PRIMARY KEY,
  vendor_id BIGINT NOT NULL REFERENCES vendors(id),
  bill_date DATE NOT NULL,
  due_date DATE NOT NULL,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','open','paid','overdue')),
  memo TEXT NOT NULL DEFAULT '',
  total NUMERIC(12,2) NOT NULL DEFAULT 0,
  amount_paid NUMERIC(12,2) NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS bill_items (
  id BIGSERIAL PRIMARY KEY,
  bill_id BIGINT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
  item_id BIGINT REFERENCES items(id),
  description TEXT NOT NULL DEFAULT '',
  quantity NUMERIC(12,2) NOT NULL DEFAULT 0,
  unit_price NUMERIC(12,2) NOT NULL DEFAULT 0,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  expense_account_id BIGINT REFERENCES accounts(id)
);

CREATE TABLE IF NOT EXISTS bill_payments (
  id BIGSERIAL PRIMARY KEY,
  vendor_id BIGINT NOT NULL REFERENCES vendors(id),
  bill_id BIGINT NOT NULL REFERENCES bills(id),
  date DATE NOT NULL,
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  method TEXT NOT NULL DEFAULT '',
  memo TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Inventory fields on items and the transaction history that drives them.
ALTER TABLE items ADD COLUMN IF NOT EXISTS sku TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN IF NOT EXISTS track_inventory BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE items ADD COLUMN IF NOT EXISTS quantity_on_hand NUMERIC(12,2) NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS reorder_point NUMERIC(12,2) NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS cost NUMERIC(12,2) NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN IF NOT EXISTS inventory_account_id BIGINT REFERENCES accounts(id);
ALTER TABLE items ADD COLUMN IF NOT EXISTS preferred_vendor_id BIGINT REFERENCES vendors(id);

CREATE TABLE IF NOT EXISTS inventory_transactions (
  id BIGSERIAL PRIMARY KEY,
  item_id BIGINT NOT NULL REFERENCES items(id),
  date DATE NOT NULL,
  type TEXT NOT NULL CHECK (type IN ('receipt','sale','adjustment')),
  quantity NUMERIC(12,2) NOT NULL DEFAULT 0,
  unit_cost NUMERIC(12,2) NOT NULL DEFAULT 0,
  reference TEXT NOT NULL DEFAULT '',
  memo TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Invoice totals remain pre-tax so existing consumers keep working; tax is additive.
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS tax_code_id BIGINT REFERENCES tax_codes(id);
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS tax_amount NUMERIC(12,2) NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS time_entries (
  id BIGSERIAL PRIMARY KEY,
  customer_id BIGINT NOT NULL REFERENCES customers(id),
  item_id BIGINT REFERENCES items(id),
  employee TEXT NOT NULL DEFAULT '',
  date DATE NOT NULL,
  hours NUMERIC(12,2) NOT NULL DEFAULT 0,
  rate NUMERIC(12,2) NOT NULL DEFAULT 0,
  billable BOOLEAN NOT NULL DEFAULT true,
  invoiced BOOLEAN NOT NULL DEFAULT false,
  description TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS budgets (
  id BIGSERIAL PRIMARY KEY,
  year INTEGER NOT NULL,
  month INTEGER NOT NULL CHECK (month BETWEEN 1 AND 12),
  account_id BIGINT NOT NULL REFERENCES accounts(id),
  amount NUMERIC(12,2) NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (year, month, account_id)
);

CREATE TABLE IF NOT EXISTS recurring_templates (
  id BIGSERIAL PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('invoice','expense','bill','check')),
  payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  frequency TEXT NOT NULL CHECK (frequency IN ('weekly','monthly','quarterly','yearly')),
  next_date DATE NOT NULL,
  active BOOLEAN NOT NULL DEFAULT true,
  last_run_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS users (
  id BIGSERIAL PRIMARY KEY,
  username TEXT NOT NULL UNIQUE,
  full_name TEXT NOT NULL DEFAULT '',
  role TEXT NOT NULL DEFAULT 'bookkeeper' CHECK (role IN ('admin','bookkeeper','readonly')),
  active BOOLEAN NOT NULL DEFAULT true,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS audit_log (
  id BIGSERIAL PRIMARY KEY,
  user_id BIGINT,
  action TEXT NOT NULL,
  entity TEXT NOT NULL,
  entity_id BIGINT,
  detail TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_audit_log_created_at ON audit_log (created_at);
CREATE INDEX IF NOT EXISTS idx_audit_log_entity ON audit_log (entity, entity_id);
CREATE INDEX IF NOT EXISTS idx_inventory_transactions_item_date ON inventory_transactions (item_id, date);
CREATE INDEX IF NOT EXISTS idx_bill_payments_bill ON bill_payments (bill_id);

-- ---------- Idempotent demo data ----------
-- A customer and an inventory product are needed so the new modules have
-- something to show on a fresh database (002 seeds vendors and services only).
INSERT INTO customers (name, company_name, email, phone)
SELECT 'Demo Customer', 'Demo Customer LLC', 'billing@demo.example', '555-0100'
WHERE NOT EXISTS (SELECT 1 FROM customers WHERE name = 'Demo Customer');

INSERT INTO accounts (code, name, type)
SELECT '1200', 'Inventory', 'asset'
WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE code = '1200');

INSERT INTO items (name, type, description, price, income_account_id, sku,
                   track_inventory, quantity_on_hand, reorder_point, cost, inventory_account_id)
SELECT 'Office Chair', 'product', 'Ergonomic office chair', 149,
       (SELECT id FROM accounts WHERE type = 'income' ORDER BY id LIMIT 1),
       'CHAIR-001', true, 4, 2, 85,
       (SELECT id FROM accounts WHERE code = '1200' ORDER BY id LIMIT 1)
WHERE NOT EXISTS (SELECT 1 FROM items WHERE name = 'Office Chair');

INSERT INTO estimates (customer_id, estimate_date, expiration_date, status, memo, message, total)
SELECT c.id, (CURRENT_DATE - INTERVAL '10 days')::date, (CURRENT_DATE + INTERVAL '20 days')::date,
       'sent', 'seed estimate 1', 'Thank you for considering us.', 500
FROM customers c
WHERE c.name = 'Demo Customer'
  AND NOT EXISTS (SELECT 1 FROM estimates WHERE memo = 'seed estimate 1');

INSERT INTO estimate_items (estimate_id, item_id, description, quantity, unit_price, amount)
SELECT e.id, (SELECT id FROM items WHERE name = 'Consulting' ORDER BY id LIMIT 1),
       'Consulting', 2, 150, 300
FROM estimates e
WHERE e.memo = 'seed estimate 1'
  AND NOT EXISTS (SELECT 1 FROM estimate_items ei WHERE ei.estimate_id = e.id);

INSERT INTO estimate_items (estimate_id, item_id, description, quantity, unit_price, amount)
SELECT e.id, (SELECT id FROM items WHERE name = 'Office Chair' ORDER BY id LIMIT 1),
       'Office Chair', 1, 200, 200
FROM estimates e
WHERE e.memo = 'seed estimate 1'
  AND EXISTS (SELECT 1 FROM estimate_items ei WHERE ei.estimate_id = e.id)
  AND NOT EXISTS (SELECT 1 FROM estimate_items ei WHERE ei.estimate_id = e.id AND ei.description = 'Office Chair');

INSERT INTO estimates (customer_id, estimate_date, expiration_date, status, memo, message, total)
SELECT c.id, (CURRENT_DATE - INTERVAL '3 days')::date, (CURRENT_DATE + INTERVAL '27 days')::date,
       'draft', 'seed estimate 2', '', 120
FROM customers c
WHERE c.name = 'Demo Customer'
  AND NOT EXISTS (SELECT 1 FROM estimates WHERE memo = 'seed estimate 2');

INSERT INTO estimate_items (estimate_id, item_id, description, quantity, unit_price, amount)
SELECT e.id, (SELECT id FROM items WHERE name = 'Consulting' ORDER BY id LIMIT 1),
       'Consulting', 1, 120, 120
FROM estimates e
WHERE e.memo = 'seed estimate 2'
  AND NOT EXISTS (SELECT 1 FROM estimate_items ei WHERE ei.estimate_id = e.id);

INSERT INTO purchase_orders (vendor_id, po_date, expected_date, status, memo, total)
SELECT v.id, (CURRENT_DATE - INTERVAL '8 days')::date, (CURRENT_DATE + INTERVAL '7 days')::date,
       'sent', 'seed purchase order', 425
FROM vendors v
WHERE v.name = 'Acme Supplies'
  AND NOT EXISTS (SELECT 1 FROM purchase_orders WHERE memo = 'seed purchase order');

INSERT INTO purchase_order_items (purchase_order_id, item_id, description, quantity, unit_price, amount)
SELECT po.id, (SELECT id FROM items WHERE name = 'Office Chair' ORDER BY id LIMIT 1),
       'Office Chair', 5, 85, 425
FROM purchase_orders po
WHERE po.memo = 'seed purchase order'
  AND NOT EXISTS (SELECT 1 FROM purchase_order_items poi WHERE poi.purchase_order_id = po.id);

INSERT INTO bills (vendor_id, bill_date, due_date, status, memo, total, amount_paid)
SELECT v.id, (CURRENT_DATE - INTERVAL '6 days')::date, (CURRENT_DATE + INTERVAL '24 days')::date,
       'open', 'seed bill', 250, 0
FROM vendors v
WHERE v.name = 'Acme Supplies'
  AND NOT EXISTS (SELECT 1 FROM bills WHERE memo = 'seed bill');

INSERT INTO bill_items (bill_id, item_id, description, quantity, unit_price, amount, expense_account_id)
SELECT b.id, (SELECT id FROM items WHERE name = 'Office Chair' ORDER BY id LIMIT 1),
       'Office Chair', 2, 125, 250,
       (SELECT id FROM accounts WHERE code = '6000' ORDER BY id LIMIT 1)
FROM bills b
WHERE b.memo = 'seed bill'
  AND NOT EXISTS (SELECT 1 FROM bill_items bi WHERE bi.bill_id = b.id);

INSERT INTO inventory_transactions (item_id, date, type, quantity, unit_cost, reference, memo)
SELECT i.id, (CURRENT_DATE - INTERVAL '30 days')::date, 'receipt', 10, 85, 'seed receipt', 'seed inventory receipt'
FROM items i
WHERE i.name = 'Office Chair'
  AND NOT EXISTS (SELECT 1 FROM inventory_transactions WHERE memo = 'seed inventory receipt');

INSERT INTO inventory_transactions (item_id, date, type, quantity, unit_cost, reference, memo)
SELECT i.id, (CURRENT_DATE - INTERVAL '15 days')::date, 'sale', -3, 85, 'seed sale', 'seed inventory sale'
FROM items i
WHERE i.name = 'Office Chair'
  AND NOT EXISTS (SELECT 1 FROM inventory_transactions WHERE memo = 'seed inventory sale');

INSERT INTO inventory_transactions (item_id, date, type, quantity, unit_cost, reference, memo)
SELECT i.id, (CURRENT_DATE - INTERVAL '2 days')::date, 'adjustment', -3, 85, 'seed count', 'seed inventory adjustment'
FROM items i
WHERE i.name = 'Office Chair'
  AND NOT EXISTS (SELECT 1 FROM inventory_transactions WHERE memo = 'seed inventory adjustment');

INSERT INTO time_entries (customer_id, item_id, employee, date, hours, rate, billable, invoiced, description)
SELECT c.id, (SELECT id FROM items WHERE name = 'Consulting' ORDER BY id LIMIT 1), 'Jane Doe',
       (CURRENT_DATE - INTERVAL '11 days')::date, 2, 120, true, false, 'seed time entry 1'
FROM customers c
WHERE c.name = 'Demo Customer'
  AND NOT EXISTS (SELECT 1 FROM time_entries WHERE description = 'seed time entry 1');

INSERT INTO time_entries (customer_id, item_id, employee, date, hours, rate, billable, invoiced, description)
SELECT c.id, (SELECT id FROM items WHERE name = 'Service' ORDER BY id LIMIT 1), 'John Smith',
       (CURRENT_DATE - INTERVAL '5 days')::date, 3, 75, false, false, 'seed time entry 2'
FROM customers c
WHERE c.name = 'Demo Customer'
  AND NOT EXISTS (SELECT 1 FROM time_entries WHERE description = 'seed time entry 2');

INSERT INTO budgets (year, month, account_id, amount)
SELECT date_part('year', CURRENT_DATE)::int, date_part('month', CURRENT_DATE)::int, a.id, 5000
FROM accounts a
WHERE a.code = '4000'
  AND NOT EXISTS (SELECT 1 FROM budgets b
                  WHERE b.year = date_part('year', CURRENT_DATE)::int
                    AND b.month = date_part('month', CURRENT_DATE)::int
                    AND b.account_id = a.id);

INSERT INTO budgets (year, month, account_id, amount)
SELECT date_part('year', CURRENT_DATE)::int, date_part('month', CURRENT_DATE)::int, a.id, 750
FROM accounts a
WHERE a.code = '6000'
  AND NOT EXISTS (SELECT 1 FROM budgets b
                  WHERE b.year = date_part('year', CURRENT_DATE)::int
                    AND b.month = date_part('month', CURRENT_DATE)::int
                    AND b.account_id = a.id);

INSERT INTO budgets (year, month, account_id, amount)
SELECT date_part('year', CURRENT_DATE)::int,
       LEAST(12, date_part('month', CURRENT_DATE)::int + 1)::int, a.id, 6000
FROM accounts a
WHERE a.code = '4000'
  AND NOT EXISTS (SELECT 1 FROM budgets b
                  WHERE b.year = date_part('year', CURRENT_DATE)::int
                    AND b.month = LEAST(12, date_part('month', CURRENT_DATE)::int + 1)::int
                    AND b.account_id = a.id);

INSERT INTO recurring_templates (kind, payload, frequency, next_date, active)
SELECT 'invoice',
       jsonb_build_object('customer_id', (SELECT id FROM customers WHERE name = 'Demo Customer' ORDER BY id LIMIT 1),
                          'memo', 'seed recurring invoice', 'total', 120,
                          'items', jsonb_build_array(jsonb_build_object('description', 'Consulting', 'quantity', 1, 'unit_price', 120))),
       'monthly', (CURRENT_DATE + INTERVAL '30 days')::date, true
WHERE NOT EXISTS (SELECT 1 FROM recurring_templates WHERE payload->>'memo' = 'seed recurring invoice');

INSERT INTO users (username, full_name, role, active)
SELECT 'admin', 'Administrator', 'admin', true
WHERE NOT EXISTS (SELECT 1 FROM users WHERE username = 'admin');
