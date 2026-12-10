-- ============================================================
-- SALES DOCUMENTS (Quotation / Sales Order)
-- Alur grosir: quotation → approved → sales_order → invoice (transactions)
-- ============================================================
CREATE TABLE sales_documents (
    id BIGSERIAL PRIMARY KEY,
    doc_no VARCHAR(50) UNIQUE NOT NULL,
    doc_type sales_doc_type NOT NULL,
    status sales_doc_status NOT NULL DEFAULT 'draft',

    -- Relasi
    customer_id BIGINT NOT NULL REFERENCES customers(id),
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    created_by BIGINT NOT NULL REFERENCES users(id),

    -- Parent (quotation → sales_order)
    parent_id BIGINT REFERENCES sales_documents(id),
    converted_transaction_id BIGINT REFERENCES transactions(id),

    -- Pricing
    subtotal NUMERIC(14,2) NOT NULL DEFAULT 0,
    discount NUMERIC(14,2) DEFAULT 0,
    tax NUMERIC(14,2) DEFAULT 0,
    delivery_fee NUMERIC(14,2) DEFAULT 0,
    total NUMERIC(14,2) NOT NULL DEFAULT 0,

    -- Delivery
    delivery_address_id BIGINT REFERENCES customer_addresses(id),
    expected_delivery_date DATE,

    -- Terms
    payment_terms_days INT DEFAULT 0,

    -- Validity (untuk quotation)
    valid_until DATE,
    note TEXT,

    -- Timestamps
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    approved_at TIMESTAMPTZ,
    approved_by BIGINT REFERENCES users(id),
    sent_at TIMESTAMPTZ,
    expired_at TIMESTAMPTZ
);

CREATE INDEX idx_sales_doc_customer
    ON sales_documents(customer_id, created_at DESC);
CREATE INDEX idx_sales_doc_status
    ON sales_documents(status)
    WHERE status IN ('draft','sent','approved','partial');
CREATE INDEX idx_sales_doc_type ON sales_documents(doc_type);

CREATE TRIGGER trg_sales_doc_updated
    BEFORE UPDATE ON sales_documents
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ============================================================
-- SALES DOCUMENT ITEMS
-- ============================================================
CREATE TABLE sales_document_items (
    id BIGSERIAL PRIMARY KEY,
    doc_id BIGINT NOT NULL REFERENCES sales_documents(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),

    -- Snapshot produk
    product_name TEXT NOT NULL,
    sku TEXT NOT NULL,
    unit_id BIGINT REFERENCES units(id),

    qty INT NOT NULL CHECK (qty > 0),
    unit_price NUMERIC(14,2) NOT NULL,
    discount NUMERIC(14,2) DEFAULT 0,
    subtotal NUMERIC(14,2) NOT NULL,

    qty_fulfilled INT DEFAULT 0,
    note TEXT,
    sort_order INT DEFAULT 0
);

CREATE INDEX idx_sales_doc_items_doc ON sales_document_items(doc_id);
