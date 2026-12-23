ALTER TABLE stores ADD COLUMN IF NOT EXISTS code VARCHAR(50);

UPDATE stores
SET code = COALESCE(NULLIF(code, ''), 'STR-' || id::text)
WHERE code IS NULL OR code = '';

CREATE UNIQUE INDEX IF NOT EXISTS idx_stores_code
    ON stores(code)
    WHERE code IS NOT NULL AND code <> '';
