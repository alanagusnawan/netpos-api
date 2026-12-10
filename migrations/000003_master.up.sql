-- ============================================================
-- UNITS (CRUD-able, dengan konversi)
-- ============================================================
CREATE TABLE units (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(20) UNIQUE NOT NULL,          -- 'pcs', 'box', 'kg'
    name VARCHAR(50) NOT NULL,                 -- 'Pieces', 'Box', 'Kilogram'
    symbol VARCHAR(10),                        -- 'pcs', 'box', 'kg'
    type VARCHAR(20) NOT NULL DEFAULT 'count'
        CHECK (type IN ('count','weight','volume','length')),
    is_decimal BOOLEAN DEFAULT FALSE,
    base_unit_id BIGINT REFERENCES units(id),  -- box → base = pcs
    conversion_factor NUMERIC(14,4) DEFAULT 1 CHECK (conversion_factor > 0),
    sort_order INT DEFAULT 0,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_units_active ON units(is_active) WHERE is_active = TRUE;

-- ============================================================
-- CATEGORIES
-- ============================================================
CREATE TABLE categories (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) UNIQUE NOT NULL,
    parent_id BIGINT REFERENCES categories(id),
    sort_order INT DEFAULT 0,
    icon_url TEXT,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- BRANDS
-- ============================================================
CREATE TABLE brands (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) UNIQUE NOT NULL,
    logo_url TEXT,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- WAREHOUSES (Multi-lokasi)
-- ============================================================
CREATE TABLE warehouses (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(50) UNIQUE,
    name VARCHAR(255) NOT NULL,
    type VARCHAR(20) NOT NULL DEFAULT 'store'
        CHECK (type IN ('store','warehouse')),
    store_id BIGINT REFERENCES stores(id),
    location TEXT,
    is_default BOOLEAN DEFAULT FALSE,
    is_sellable BOOLEAN DEFAULT TRUE,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Hanya boleh 1 default warehouse per store
CREATE UNIQUE INDEX uq_warehouse_default 
    ON warehouses(store_id) 
    WHERE is_default = TRUE AND store_id IS NOT NULL;

-- FK dari users ke warehouses
ALTER TABLE users 
    ADD CONSTRAINT fk_users_default_warehouse
    FOREIGN KEY (default_warehouse_id) REFERENCES warehouses(id);

-- ============================================================
-- TRIGGERS
-- ============================================================
CREATE TRIGGER trg_units_updated 
    BEFORE UPDATE ON units 
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_categories_updated 
    BEFORE UPDATE ON categories 
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_brands_updated 
    BEFORE UPDATE ON brands 
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_warehouses_updated 
    BEFORE UPDATE ON warehouses 
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
