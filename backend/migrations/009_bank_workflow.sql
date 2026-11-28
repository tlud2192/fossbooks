ALTER TABLE bank_transactions ADD COLUMN IF NOT EXISTS check_number TEXT NOT NULL DEFAULT '';
ALTER TABLE bank_transactions ADD COLUMN IF NOT EXISTS transfer_pair_id BIGINT REFERENCES bank_transactions(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_bank_transactions_transfer_pair_id ON bank_transactions(transfer_pair_id);
