-- ============================================================
-- TAX RATES (multi tarif pajak)
-- ============================================================
CREATE TABLE tax_rates (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(20) UNIQUE NOT NULL,       -- 'PPN11', 'PPN0', 'PPh23'
    name VARCHAR(100) NOT NULL,
    rate NUMERIC(5,2) NOT NULL CHECK (rate >= 0 AND rate <= 100),
    type VARCHAR(20) NOT NULL
        CHECK (type IN ('output','input','withholding')),
        -- output = PPN keluaran (jual)
        -- input = PPN masukan (beli)
        -- withholding = PPh 23/21 (potong)

    coa_id BIGINT REFERENCES chart_of_accounts(id),
    is_default BOOLEAN DEFAULT FALSE,
    is_active BOOLEAN DEFAULT TRUE,
    description TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_tax_rates_active
    ON tax_rates(is_active)
    WHERE is_active = TRUE;
CREATE UNIQUE INDEX uq_tax_rates_default
    ON tax_rates(type)
    WHERE is_default = TRUE;

CREATE TRIGGER trg_tax_rates_updated
    BEFORE UPDATE ON tax_rates
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- FK dari products dan stores
ALTER TABLE stores
    ADD CONSTRAINT fk_stores_default_tax
    FOREIGN KEY (default_tax_rate_id) REFERENCES tax_rates(id);

ALTER TABLE products
    ADD CONSTRAINT fk_products_tax_rate
    FOREIGN KEY (tax_rate_id) REFERENCES tax_rates(id);

-- ============================================================
-- TAX INVOICES (Faktur Pajak — untuk PKP)
-- ============================================================
CREATE TABLE tax_invoices (
    id BIGSERIAL PRIMARY KEY,
    tax_invoice_no VARCHAR(50) UNIQUE NOT NULL,   -- nomor seri DJP
    transaction_id BIGINT NOT NULL REFERENCES transactions(id),
    issued_date DATE NOT NULL,

    dpp NUMERIC(14,2) NOT NULL,                   -- Dasar Pengenaan Pajak
    ppn_amount NUMERIC(14,2) NOT NULL,

    customer_name VARCHAR(255),
    customer_npwp VARCHAR(20),
    customer_address TEXT,

    status VARCHAR(20) DEFAULT 'issued'
        CHECK (status IN ('issued','cancelled','replaced')),
    cancelled_at TIMESTAMPTZ,
    replaced_by_id BIGINT REFERENCES tax_invoices(id),

    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_tax_invoices_tx ON tax_invoices(transaction_id);
CREATE INDEX idx_tax_invoices_date ON tax_invoices(issued_date DESC);
CREATE INDEX idx_tax_invoices_status
    ON tax_invoices(status)
    WHERE status = 'issued';
