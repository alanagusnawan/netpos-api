-- ============================================================
-- SHIFTS (sesi kasir)
-- ============================================================
CREATE TABLE shifts (
    id BIGSERIAL PRIMARY KEY,
    cashier_id BIGINT NOT NULL REFERENCES users(id),
    store_id BIGINT NOT NULL REFERENCES stores(id),
    warehouse_id BIGINT REFERENCES warehouses(id),   -- NOT NULL di 000042
    opening_time TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    closing_time TIMESTAMPTZ,
    opening_cash NUMERIC(14,2) NOT NULL DEFAULT 0,
    expected_cash NUMERIC(14,2),
    actual_cash NUMERIC(14,2),
    difference NUMERIC(14,2),
    total_sales NUMERIC(14,2) DEFAULT 0,
    total_transactions INT DEFAULT 0,
    status shift_status NOT NULL DEFAULT 'open',
    note TEXT
);

CREATE INDEX idx_shifts_cashier ON shifts(cashier_id, opening_time DESC);
CREATE INDEX idx_shifts_open ON shifts(store_id) WHERE status = 'open';

-- ============================================================
-- CASH MOVEMENTS (kas in/out di luar penjualan)
-- ============================================================
CREATE TABLE cash_movements (
    id BIGSERIAL PRIMARY KEY,
    shift_id BIGINT NOT NULL REFERENCES shifts(id),
    type VARCHAR(20) NOT NULL CHECK (type IN ('in','out')),
    amount NUMERIC(14,2) NOT NULL,
    reason TEXT,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- TRANSACTIONS (header)
-- ============================================================
CREATE TABLE transactions (
    id BIGSERIAL PRIMARY KEY,
    invoice_no VARCHAR(50) UNIQUE NOT NULL,
    store_id BIGINT NOT NULL REFERENCES stores(id),
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    cashier_id BIGINT NOT NULL REFERENCES users(id),
    shift_id BIGINT REFERENCES shifts(id),
    customer_id BIGINT REFERENCES customers(id),
    
    -- Subtotal & total
    subtotal NUMERIC(14,2) NOT NULL DEFAULT 0,
    item_discount NUMERIC(14,2) DEFAULT 0,
    order_discount NUMERIC(14,2) DEFAULT 0,
    tax_total NUMERIC(14,2) DEFAULT 0,
    rounding NUMERIC(14,2) DEFAULT 0,
    total NUMERIC(14,2) NOT NULL DEFAULT 0,
    paid_amount NUMERIC(14,2) DEFAULT 0,
    change_amount NUMERIC(14,2) DEFAULT 0,
    
    -- Status
    payment_status payment_status DEFAULT 'unpaid',
    status transaction_status DEFAULT 'draft',
    
    -- Tempo (untuk grosir)
    payment_type VARCHAR(10) NOT NULL DEFAULT 'cash'
        CHECK (payment_type IN ('cash','tempo')),
    due_date DATE,
    
    -- Delivery (untuk grosir)
    delivery_status VARCHAR(20) DEFAULT 'none'
        CHECK (delivery_status IN ('none','pending','preparing','in_transit','delivered','failed')),
    delivery_address_id BIGINT REFERENCES customer_addresses(id),
    delivery_address TEXT,
    delivery_fee NUMERIC(14,2) DEFAULT 0,
    delivered_at TIMESTAMPTZ,
    delivered_by BIGINT REFERENCES users(id),
    
    -- Meta
    promotion_id BIGINT REFERENCES promotions(id),
    note TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    cancel_reason TEXT
);

CREATE INDEX idx_tx_created ON transactions(created_at DESC);
CREATE INDEX idx_tx_completed ON transactions(created_at DESC) WHERE status = 'completed';
CREATE INDEX idx_tx_cashier ON transactions(cashier_id, created_at DESC);
CREATE INDEX idx_tx_customer ON transactions(customer_id, created_at DESC) 
    WHERE customer_id IS NOT NULL;
CREATE INDEX idx_tx_shift ON transactions(shift_id) WHERE shift_id IS NOT NULL;
CREATE INDEX idx_tx_warehouse ON transactions(warehouse_id, created_at DESC);
CREATE INDEX idx_tx_invoice_no ON transactions(invoice_no);
CREATE INDEX idx_tx_due_date ON transactions(due_date) 
    WHERE payment_type = 'tempo' AND payment_status != 'paid';

-- ============================================================
-- TRANSACTION ITEMS (snapshot lengkap)
-- ============================================================
CREATE TABLE transaction_items (
    id BIGSERIAL PRIMARY KEY,
    transaction_id BIGINT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    product_id BIGINT,
    variant_id BIGINT,
    batch_id BIGINT,
    source_warehouse_id BIGINT REFERENCES warehouses(id),  -- NOT NULL di 000042
    
    -- Snapshot data produk saat transaksi
    product_name TEXT NOT NULL,
    sku TEXT NOT NULL,
    variant_name TEXT,
    unit_id BIGINT REFERENCES units(id),
    unit_code VARCHAR(20),
    unit_name VARCHAR(50),
    unit_conversion_factor NUMERIC(14,4) DEFAULT 1,
    
    -- Qty & harga
    qty INT NOT NULL CHECK (qty > 0),
    weight_qty NUMERIC(14,3) DEFAULT 0,
    unit_price NUMERIC(14,2) NOT NULL,
    unit_cost NUMERIC(14,2) DEFAULT 0,
    discount_per_item NUMERIC(14,2) DEFAULT 0,
    tax_amount NUMERIC(14,2) DEFAULT 0,
    subtotal NUMERIC(14,2) NOT NULL,
    
    note TEXT
);

CREATE INDEX idx_tx_items_tx ON transaction_items(transaction_id);
CREATE INDEX idx_tx_items_product ON transaction_items(product_id, transaction_id);
CREATE INDEX idx_tx_items_source_wh ON transaction_items(source_warehouse_id) 
    WHERE source_warehouse_id IS NOT NULL;

-- ============================================================
-- PAYMENTS (split payment)
-- ============================================================
CREATE TABLE payments (
    id BIGSERIAL PRIMARY KEY,
    transaction_id BIGINT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    method payment_method NOT NULL,
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    reference_no VARCHAR(100),
    card_last4 VARCHAR(4),
    gateway_response JSONB,
    paid_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_payments_tx ON payments(transaction_id);

-- ============================================================
-- RETURNS (customer maupun supplier)
-- ============================================================
CREATE TABLE returns (
    id BIGSERIAL PRIMARY KEY,
    return_no VARCHAR(50) UNIQUE NOT NULL,
    source return_source NOT NULL,        -- 'customer' atau 'supplier'
    transaction_id BIGINT REFERENCES transactions(id),
    supplier_id BIGINT REFERENCES suppliers(id),
    type return_type,
    reason TEXT,
    total_refund NUMERIC(14,2) NOT NULL DEFAULT 0,
    store_credit_id BIGINT REFERENCES store_credits(id),
    processed_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_returns_tx ON returns(transaction_id);

CREATE TABLE return_items (
    id BIGSERIAL PRIMARY KEY,
    return_id BIGINT NOT NULL REFERENCES returns(id) ON DELETE CASCADE,
    transaction_item_id BIGINT,
    product_id BIGINT NOT NULL,
    variant_id BIGINT,
    batch_id BIGINT,
    qty INT NOT NULL CHECK (qty > 0),
    refund_amount NUMERIC(14,2) NOT NULL,
    restock BOOLEAN DEFAULT TRUE    -- FALSE jika barang rusak
);
