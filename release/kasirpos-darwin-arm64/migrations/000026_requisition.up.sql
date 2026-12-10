-- ============================================================
-- PURCHASE REQUISITIONS (permintaan pembelian internal)
-- Alur: staf gudang minta → manager approve → jadi PO
-- ============================================================
CREATE TABLE purchase_requisitions (
    id BIGSERIAL PRIMARY KEY,
    req_no VARCHAR(50) UNIQUE NOT NULL,
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    requested_by BIGINT NOT NULL REFERENCES users(id),
    requested_at TIMESTAMPTZ DEFAULT NOW(),
    required_date DATE,

    status VARCHAR(20) DEFAULT 'draft'
        CHECK (status IN ('draft','submitted','approved','rejected','converted')),

    note TEXT,
    approved_by BIGINT REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    rejection_reason TEXT,
    converted_po_id BIGINT REFERENCES purchase_orders(id),

    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_pr_status
    ON purchase_requisitions(status)
    WHERE status IN ('draft','submitted');
CREATE INDEX idx_pr_warehouse
    ON purchase_requisitions(warehouse_id);

-- ============================================================
-- PURCHASE REQUISITION ITEMS
-- ============================================================
CREATE TABLE purchase_requisition_items (
    id BIGSERIAL PRIMARY KEY,
    requisition_id BIGINT NOT NULL REFERENCES purchase_requisitions(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    qty_requested INT NOT NULL CHECK (qty_requested > 0),
    estimated_cost NUMERIC(14,2),
    note TEXT
);

CREATE INDEX idx_pri_requisition
    ON purchase_requisition_items(requisition_id);
