-- ============================================================
-- SUPPLIERS
-- ============================================================
CREATE TABLE suppliers (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(50) UNIQUE,
    name VARCHAR(255) NOT NULL,
    contact_person VARCHAR(255),
    phone VARCHAR(50),
    email VARCHAR(255),
    address TEXT,
    payment_terms_days INT DEFAULT 30,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- PURCHASE ORDERS
-- ============================================================
CREATE TABLE purchase_orders (
    id BIGSERIAL PRIMARY KEY,
    po_number VARCHAR(50) UNIQUE NOT NULL,
    supplier_id BIGINT NOT NULL REFERENCES suppliers(id),
    warehouse_id BIGINT REFERENCES warehouses(id),
    status po_status DEFAULT 'draft',
    order_date DATE NOT NULL DEFAULT CURRENT_DATE,
    expected_date DATE,
    subtotal NUMERIC(14,2) DEFAULT 0,
    tax NUMERIC(14,2) DEFAULT 0,
    total NUMERIC(14,2) DEFAULT 0,
    paid_amount NUMERIC(14,2) DEFAULT 0,
    note TEXT,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_po_supplier ON purchase_orders(supplier_id, order_date DESC);
CREATE INDEX idx_po_status ON purchase_orders(status) 
    WHERE status IN ('draft','ordered','partial_received');

CREATE TABLE purchase_order_items (
    id BIGSERIAL PRIMARY KEY,
    po_id BIGINT NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    qty_ordered INT NOT NULL,
    qty_received INT DEFAULT 0,
    unit_cost NUMERIC(14,2) NOT NULL,
    subtotal NUMERIC(14,2) GENERATED ALWAYS AS (qty_ordered * unit_cost) STORED
);

-- ============================================================
-- GOODS RECEIPTS (penerimaan barang, bisa partial)
-- ============================================================
CREATE TABLE goods_receipts (
    id BIGSERIAL PRIMARY KEY,
    receipt_no VARCHAR(50) UNIQUE NOT NULL,
    po_id BIGINT REFERENCES purchase_orders(id),
    supplier_id BIGINT NOT NULL REFERENCES suppliers(id),
    received_at TIMESTAMPTZ DEFAULT NOW(),
    received_by BIGINT REFERENCES users(id),
    note TEXT
);

CREATE TABLE goods_receipt_items (
    id BIGSERIAL PRIMARY KEY,
    receipt_id BIGINT NOT NULL REFERENCES goods_receipts(id) ON DELETE CASCADE,
    po_item_id BIGINT REFERENCES purchase_order_items(id),
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    qty INT NOT NULL CHECK (qty > 0),
    unit_cost NUMERIC(14,2) NOT NULL,
    batch_no VARCHAR(100),
    expired_date DATE
);

-- ============================================================
-- PRODUCT SUPPLIERS (mapping produk → supplier)
-- ============================================================
CREATE TABLE product_suppliers (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id BIGINT REFERENCES product_variants(id) ON DELETE CASCADE,
    supplier_id BIGINT NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
    
    supplier_sku VARCHAR(100),
    last_cost NUMERIC(14,2) DEFAULT 0,
    min_order_qty INT DEFAULT 1,
    lead_time_days INT DEFAULT 1,
    is_preferred BOOLEAN DEFAULT FALSE,
    is_active BOOLEAN DEFAULT TRUE,
    last_purchase_at TIMESTAMPTZ,
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (product_id, variant_id, supplier_id)
);

CREATE INDEX idx_prod_supp_product 
    ON product_suppliers(product_id) 
    WHERE is_active = TRUE;
CREATE UNIQUE INDEX uq_prod_supp_preferred 
    ON product_suppliers(product_id, variant_id) 
    WHERE is_preferred = TRUE;
