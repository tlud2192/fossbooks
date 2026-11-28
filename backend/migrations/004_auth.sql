-- Real authentication: password hashes and token invalidation support.
-- Existing demo users receive the default password "admin123"; the login
-- screen prompts users to change it after signing in.
ALTER TABLE users ADD COLUMN IF NOT EXISTS password_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS token_version INTEGER NOT NULL DEFAULT 0;

UPDATE users SET password_hash = '$2a$10$W4JZCsfPleDKJUA0yHVBtO692IV5D3/iKaQEJFFB1ph5zk8XPdHp2'
WHERE password_hash = '';
