-- ============================================================
-- SETTINGS (per-store / per-warehouse, JSONB flexibel)
-- ============================================================
CREATE TABLE settings (
    id BIGSERIAL PRIMARY KEY,
    key VARCHAR(100) NOT NULL,
    store_id BIGINT REFERENCES stores(id),
    warehouse_id BIGINT REFERENCES warehouses(id),
    value JSONB NOT NULL,
    description TEXT,
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_settings_key ON settings(key, COALESCE(store_id, 0), COALESCE(warehouse_id, 0));

-- ============================================================
-- FUNCTION: get setting dengan fallback hierarchy
-- Priority: warehouse-specific > store-specific > global
-- ============================================================
CREATE OR REPLACE FUNCTION get_setting(
    p_key VARCHAR,
    p_store_id BIGINT DEFAULT NULL,
    p_warehouse_id BIGINT DEFAULT NULL
) RETURNS JSONB AS $$
    SELECT value FROM settings
    WHERE key = p_key
      AND (store_id = p_store_id OR store_id IS NULL)
      AND (warehouse_id = p_warehouse_id OR warehouse_id IS NULL)
    ORDER BY
        warehouse_id NULLS LAST,
        store_id NULLS LAST
    LIMIT 1;
$$ LANGUAGE sql STABLE;
