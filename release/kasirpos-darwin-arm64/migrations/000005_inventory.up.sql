-- ============================================================
-- INVENTORY (SOURCE OF TRUTH untuk stok)
-- ============================================================
CREATE TABLE inventory (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id BIGINT REFERENCES product_variants(id) ON DELETE CASCADE,
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    
    stock INT NOT NULL DEFAULT 0 CHECK (stock >= 0),
    weight_stock NUMERIC(14,3) DEFAULT 0,
    reserved INT NOT NULL DEFAULT 0 CHECK (reserved >= 0),
    avg_cost NUMERIC(14,2) DEFAULT 0,
    
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (product_id, variant_id, warehouse_id)
);

CREATE INDEX idx_inventory_warehouse ON inventory(warehouse_id);
CREATE INDEX idx_inventory_product ON inventory(product_id);

-- ============================================================
-- PRODUCT BATCHES (untuk FEFO tracking)
-- ============================================================
CREATE TABLE product_batches (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id BIGINT REFERENCES product_variants(id) ON DELETE CASCADE,
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    
    batch_no VARCHAR(100) NOT NULL,
    qty_in INT NOT NULL,
    qty_remaining INT NOT NULL,
    expired_date DATE,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    cost NUMERIC(14,2) NOT NULL DEFAULT 0,
    
    supplier_id BIGINT,     -- FK di 000042_bugfixes
    po_item_id BIGINT,      -- FK di 000042_bugfixes
    
    status VARCHAR(20) DEFAULT 'active'
        CHECK (status IN ('active','expired','depleted')),
    UNIQUE (product_id, variant_id, warehouse_id, batch_no)
);

CREATE INDEX idx_batches_product ON product_batches(product_id, status);
CREATE INDEX idx_batches_expiry ON product_batches(expired_date) 
    WHERE status = 'active' AND qty_remaining > 0;
CREATE INDEX idx_batches_warehouse_expiry 
    ON product_batches(warehouse_id, expired_date) 
    WHERE status = 'active' AND qty_remaining > 0;

-- ============================================================
-- STOCK MOVEMENTS (audit trail semua pergerakan)
-- ============================================================
CREATE TABLE stock_movements (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL,
    variant_id BIGINT,
    batch_id BIGINT,
    warehouse_id BIGINT NOT NULL,
    
    type stock_move_type NOT NULL,
    qty INT NOT NULL,               -- + masuk, - keluar
    weight_qty NUMERIC(14,3) DEFAULT 0,
    stock_before INT NOT NULL,
    stock_after INT NOT NULL,
    unit_cost NUMERIC(14,2) DEFAULT 0,
    
    reference_type VARCHAR(50),     -- 'transaction', 'po', 'return', 'opname'
    reference_id BIGINT,
    reason_id BIGINT,               -- FK di 000025_stock_reason
    note TEXT,
    created_by BIGINT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_stock_mov_product ON stock_movements(product_id, created_at DESC);
CREATE INDEX idx_stock_mov_ref ON stock_movements(reference_type, reference_id);
CREATE INDEX idx_stock_mov_warehouse ON stock_movements(warehouse_id, created_at DESC);
CREATE INDEX idx_stock_mov_created ON stock_movements(created_at DESC);

-- ============================================================
-- STOCK OPNAMES (hitung fisik)
-- ============================================================
CREATE TABLE stock_opnames (
    id BIGSERIAL PRIMARY KEY,
    opname_no VARCHAR(50) UNIQUE NOT NULL,
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    status VARCHAR(20) DEFAULT 'draft'
        CHECK (status IN ('draft','counting','completed')),
    started_at TIMESTAMPTZ DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    created_by BIGINT REFERENCES users(id),
    approved_by BIGINT REFERENCES users(id),
    total_difference_value NUMERIC(14,2) DEFAULT 0,
    note TEXT
);

CREATE TABLE stock_opname_items (
    id BIGSERIAL PRIMARY KEY,
    opname_id BIGINT NOT NULL REFERENCES stock_opnames(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    system_qty INT NOT NULL,
    counted_qty INT NOT NULL,
    difference INT GENERATED ALWAYS AS (counted_qty - system_qty) STORED,
    unit_cost NUMERIC(14,2) DEFAULT 0,
    difference_value NUMERIC(14,2) GENERATED ALWAYS AS 
        ((counted_qty - system_qty) * unit_cost) STORED,
    reason VARCHAR(100)
);

CREATE INDEX idx_opname_items_opname ON stock_opname_items(opname_id);

-- ============================================================
-- TRIGGER: sync inventory → products.stock & reserved_stock
-- ============================================================
-- NOTE: versi awal ini hanya sync stock. Versi LENGKAP (dengan reserved)
-- ada di 000042_bugfixes.up.sql. Jalankan migration 042 setelah semua migrasi.
CREATE OR REPLACE FUNCTION sync_product_stock()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        UPDATE products 
        SET stock = (
            SELECT COALESCE(SUM(stock),0) FROM inventory 
            WHERE product_id = OLD.product_id
        )
        WHERE id = OLD.product_id;
        RETURN OLD;
    ELSE
        UPDATE products 
        SET stock = (
            SELECT COALESCE(SUM(stock),0) FROM inventory 
            WHERE product_id = NEW.product_id
        )
        WHERE id = NEW.product_id;
        RETURN NEW;
    END IF;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_sync_product_stock 
    AFTER INSERT OR UPDATE OR DELETE ON inventory
    FOR EACH ROW EXECUTE FUNCTION sync_product_stock();
