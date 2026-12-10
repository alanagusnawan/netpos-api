-- ============================================================
-- FIXED ASSETS (aset tetap: rak, chiller, kendaraan, dll)
-- ============================================================
CREATE TABLE fixed_assets (
    id BIGSERIAL PRIMARY KEY,
    asset_code VARCHAR(50) UNIQUE NOT NULL,
    name VARCHAR(255) NOT NULL,
    category VARCHAR(50),
        -- 'kendaraan','peralatan_toko','komputer','bangunan','tanah'

    purchase_date DATE NOT NULL,
    purchase_cost NUMERIC(14,2) NOT NULL CHECK (purchase_cost > 0),
    residual_value NUMERIC(14,2) DEFAULT 0,       -- nilai sisa di akhir umur
    useful_life_months INT NOT NULL CHECK (useful_life_months > 0),
    depreciation_method VARCHAR(20) DEFAULT 'straight_line'
        CHECK (depreciation_method IN ('straight_line','declining_balance')),

    -- Akun terkait
    asset_account_id BIGINT REFERENCES chart_of_accounts(id),
    accumulated_depreciation_account_id BIGINT REFERENCES chart_of_accounts(id),
    depreciation_expense_account_id BIGINT REFERENCES chart_of_accounts(id),

    -- Lokasi & status
    location VARCHAR(100),
    warehouse_id BIGINT REFERENCES warehouses(id),
    status VARCHAR(20) DEFAULT 'active'
        CHECK (status IN ('active','disposed','maintenance')),

    -- Disposal
    disposal_date DATE,
    disposal_value NUMERIC(14,2),

    note TEXT,
    image_url TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_assets_status
    ON fixed_assets(status)
    WHERE status = 'active';

CREATE TRIGGER trg_assets_updated
    BEFORE UPDATE ON fixed_assets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ============================================================
-- ASSET DEPRECIATIONS (penyusutan per bulan)
-- ============================================================
CREATE TABLE asset_depreciations (
    id BIGSERIAL PRIMARY KEY,
    asset_id BIGINT NOT NULL REFERENCES fixed_assets(id) ON DELETE CASCADE,
    period_year INT NOT NULL,
    period_month INT NOT NULL CHECK (period_month BETWEEN 1 AND 12),

    depreciation_amount NUMERIC(14,2) NOT NULL CHECK (depreciation_amount >= 0),
    accumulated_after NUMERIC(14,2) NOT NULL,     -- akumulasi setelah penyusutan ini
    book_value_after NUMERIC(14,2) NOT NULL,      -- nilai buku setelah penyusutan

    journal_entry_id BIGINT REFERENCES journal_entries(id),
    is_posted BOOLEAN DEFAULT FALSE,

    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (asset_id, period_year, period_month)
);

CREATE INDEX idx_depr_period
    ON asset_depreciations(period_year, period_month);
CREATE INDEX idx_depr_unposted
    ON asset_depreciations(period_year, period_month)
    WHERE is_posted = FALSE;

-- ============================================================
-- FUNCTION: hitung penyusutan straight-line per bulan
-- ============================================================
CREATE OR REPLACE FUNCTION calculate_monthly_depreciation(
    p_cost NUMERIC,
    p_residual NUMERIC,
    p_useful_months INT
) RETURNS NUMERIC AS $$
BEGIN
    RETURN ROUND((p_cost - p_residual) / p_useful_months, 2);
END;
$$ LANGUAGE plpgsql IMMUTABLE;
