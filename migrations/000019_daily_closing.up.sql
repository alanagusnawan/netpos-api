-- ============================================================
-- DAILY CLOSINGS (Z-Report / tutup toko harian)
-- Snapshot angka yang tidak berubah meskipun ada koreksi kemudian
-- ============================================================
CREATE TABLE daily_closings (
    id BIGSERIAL PRIMARY KEY,
    closing_no VARCHAR(50) UNIQUE NOT NULL,
    store_id BIGINT NOT NULL REFERENCES stores(id),
    warehouse_id BIGINT REFERENCES warehouses(id),
    closing_date DATE NOT NULL,

    -- Sales totals
    total_transactions INT DEFAULT 0,
    total_gross_sales NUMERIC(14,2) DEFAULT 0,
    total_discount NUMERIC(14,2) DEFAULT 0,
    total_tax NUMERIC(14,2) DEFAULT 0,
    total_net_sales NUMERIC(14,2) DEFAULT 0,
    total_refunds NUMERIC(14,2) DEFAULT 0,

    -- Payment breakdown
    total_cash NUMERIC(14,2) DEFAULT 0,
    total_qris NUMERIC(14,2) DEFAULT 0,
    total_debit NUMERIC(14,2) DEFAULT 0,
    total_credit NUMERIC(14,2) DEFAULT 0,
    total_ewallet NUMERIC(14,2) DEFAULT 0,
    total_tempo NUMERIC(14,2) DEFAULT 0,

    -- Cash reconciliation
    opening_cash NUMERIC(14,2) DEFAULT 0,
    expected_cash NUMERIC(14,2) DEFAULT 0,
    actual_cash NUMERIC(14,2) DEFAULT 0,
    cash_difference NUMERIC(14,2) DEFAULT 0,

    -- Transaction status counts
    total_completed INT DEFAULT 0,
    total_cancelled INT DEFAULT 0,
    total_refunded INT DEFAULT 0,

    -- Meta
    closed_by BIGINT REFERENCES users(id),
    closed_at TIMESTAMPTZ DEFAULT NOW(),
    note TEXT,

    -- Unique (tapi NULL warehouse masalah — diperbaiki di 000042)
    UNIQUE (store_id, warehouse_id, closing_date)
);

CREATE INDEX idx_daily_closing_date
    ON daily_closings(store_id, closing_date DESC);
