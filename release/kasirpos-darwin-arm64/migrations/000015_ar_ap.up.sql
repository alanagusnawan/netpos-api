-- ============================================================
-- CUSTOMER PAYMENTS (AR — customer bayar utang)
-- ============================================================
CREATE TABLE customer_payments (
    id BIGSERIAL PRIMARY KEY,
    payment_no VARCHAR(50) UNIQUE NOT NULL,
    customer_id BIGINT NOT NULL REFERENCES customers(id),
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    method payment_method NOT NULL,
    reference_no VARCHAR(100),
    received_by BIGINT REFERENCES users(id),
    note TEXT,
    paid_at TIMESTAMPTZ DEFAULT NOW(),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_cust_pay_customer
    ON customer_payments(customer_id, paid_at DESC);

-- ============================================================
-- CUSTOMER PAYMENT ALLOCATIONS (alokasi ke invoice tertentu)
-- 1 payment bisa untuk banyak invoice (FIFO/manual)
-- ============================================================
CREATE TABLE customer_payment_allocations (
    id BIGSERIAL PRIMARY KEY,
    payment_id BIGINT NOT NULL REFERENCES customer_payments(id) ON DELETE CASCADE,
    transaction_id BIGINT NOT NULL REFERENCES transactions(id),
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_cust_pay_alloc_tx
    ON customer_payment_allocations(transaction_id);
CREATE INDEX idx_cust_pay_alloc_payment
    ON customer_payment_allocations(payment_id);

-- ============================================================
-- SUPPLIER PAYMENTS (AP — bayar utang ke supplier)
-- ============================================================
CREATE TABLE supplier_payments (
    id BIGSERIAL PRIMARY KEY,
    payment_no VARCHAR(50) UNIQUE NOT NULL,
    supplier_id BIGINT NOT NULL REFERENCES suppliers(id),
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    method payment_method NOT NULL,
    reference_no VARCHAR(100),
    paid_by BIGINT REFERENCES users(id),
    note TEXT,
    paid_at TIMESTAMPTZ DEFAULT NOW(),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_sup_pay_supplier
    ON supplier_payments(supplier_id, paid_at DESC);

-- ============================================================
-- SUPPLIER PAYMENT ALLOCATIONS (alokasi ke PO)
-- ============================================================
CREATE TABLE supplier_payment_allocations (
    id BIGSERIAL PRIMARY KEY,
    payment_id BIGINT NOT NULL REFERENCES supplier_payments(id) ON DELETE CASCADE,
    po_id BIGINT NOT NULL REFERENCES purchase_orders(id),
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_sup_pay_alloc_po
    ON supplier_payment_allocations(po_id);
CREATE INDEX idx_sup_pay_alloc_payment
    ON supplier_payment_allocations(payment_id);
