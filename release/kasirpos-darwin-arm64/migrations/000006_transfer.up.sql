-- ============================================================
-- STOCK TRANSFERS (antargudang)
-- ============================================================
CREATE TABLE stock_transfers (
    id BIGSERIAL PRIMARY KEY,
    transfer_no VARCHAR(50) UNIQUE NOT NULL,
    from_warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    to_warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    
    status VARCHAR(20) NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft','in_transit','received','cancelled')),
    
    created_by BIGINT REFERENCES users(id),
    approved_by BIGINT REFERENCES users(id),
    sent_by BIGINT REFERENCES users(id),
    received_by BIGINT REFERENCES users(id),
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    approved_at TIMESTAMPTZ,
    sent_at TIMESTAMPTZ,
    received_at TIMESTAMPTZ,
    expected_arrival DATE,
    note TEXT,
    
    CONSTRAINT chk_different_warehouse 
        CHECK (from_warehouse_id != to_warehouse_id)
);

CREATE INDEX idx_transfers_from 
    ON stock_transfers(from_warehouse_id, created_at DESC);
CREATE INDEX idx_transfers_to 
    ON stock_transfers(to_warehouse_id, created_at DESC);
CREATE INDEX idx_transfers_in_transit 
    ON stock_transfers(to_warehouse_id) 
    WHERE status = 'in_transit';

-- ============================================================
-- STOCK TRANSFER ITEMS (dengan qty_in_transit)
-- ============================================================
CREATE TABLE stock_transfer_items (
    id BIGSERIAL PRIMARY KEY,
    transfer_id BIGINT NOT NULL REFERENCES stock_transfers(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    
    qty_requested INT NOT NULL CHECK (qty_requested > 0),
    qty_sent INT NOT NULL DEFAULT 0,
    qty_received INT NOT NULL DEFAULT 0,
    qty_in_transit INT NOT NULL DEFAULT 0,   -- KEY: qty_sent - qty_received
    
    unit_cost NUMERIC(14,2) DEFAULT 0,
    note TEXT
);

CREATE INDEX idx_transfer_items_transfer 
    ON stock_transfer_items(transfer_id);
