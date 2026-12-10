-- ============================================================
-- CHART OF ACCOUNTS (COA — master akun)
-- ============================================================
CREATE TABLE chart_of_accounts (
    id BIGSERIAL PRIMARY KEY,
    account_code VARCHAR(20) UNIQUE NOT NULL,
        -- Standar: 1000 (Kas), 1100 (Piutang), 4000 (Pendapatan), 5000 (HPP), dst
    account_name VARCHAR(255) NOT NULL,

    account_type VARCHAR(20) NOT NULL
        CHECK (account_type IN ('asset','liability','equity','revenue','expense')),
    normal_balance VARCHAR(10) NOT NULL
        CHECK (normal_balance IN ('debit','credit')),

    -- Hirarki
    parent_id BIGINT REFERENCES chart_of_accounts(id),
    is_header BOOLEAN DEFAULT FALSE,           -- TRUE = akun parent (tidak bisa posting)
    is_active BOOLEAN DEFAULT TRUE,

    description TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_coa_type
    ON chart_of_accounts(account_type)
    WHERE is_active = TRUE;
CREATE INDEX idx_coa_parent ON chart_of_accounts(parent_id);

CREATE TRIGGER trg_coa_updated
    BEFORE UPDATE ON chart_of_accounts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ============================================================
-- JOURNAL ENTRIES (header jurnal)
-- ============================================================
CREATE TABLE journal_entries (
    id BIGSERIAL PRIMARY KEY,
    entry_no VARCHAR(50) UNIQUE NOT NULL,
    entry_date DATE NOT NULL,
    description TEXT,

    -- Reference ke event bisnis
    reference_type VARCHAR(50),
        -- 'transaction','purchase','payment','expense','adjustment',
        -- 'asset_depreciation','opening_balance','stock_opname','return',
        -- 'void_transaction','gift_card_issue','store_credit_issue',
        -- 'shift_close','batch_expired','repacking','customer_payment',
        -- 'supplier_payment','goods_receipt'
    reference_id BIGINT,

    -- Totals (untuk validasi cepat)
    total_debit NUMERIC(14,2) DEFAULT 0,
    total_credit NUMERIC(14,2) DEFAULT 0,

    -- Status
    is_posted BOOLEAN DEFAULT FALSE,
    posted_at TIMESTAMPTZ,
    posted_by BIGINT REFERENCES users(id),
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW(),

    -- WAJIB: debit = credit
    CONSTRAINT chk_journal_balanced
        CHECK (total_debit = total_credit)
);

CREATE INDEX idx_je_date ON journal_entries(entry_date DESC);
CREATE INDEX idx_je_reference
    ON journal_entries(reference_type, reference_id);
CREATE INDEX idx_je_unposted
    ON journal_entries(entry_date)
    WHERE is_posted = FALSE;

-- ============================================================
-- JOURNAL LINES (detail debit/credit)
-- ============================================================
CREATE TABLE journal_lines (
    id BIGSERIAL PRIMARY KEY,
    entry_id BIGINT NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    account_id BIGINT NOT NULL REFERENCES chart_of_accounts(id),

    debit NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (debit >= 0),
    credit NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (credit >= 0),

    description TEXT,
    line_order INT DEFAULT 0,

    -- Tiap line harus debit XOR credit (tidak boleh dua-duanya)
    CONSTRAINT chk_debit_credit
        CHECK ((debit > 0 AND credit = 0) OR (debit = 0 AND credit > 0))
);

CREATE INDEX idx_jl_entry ON journal_lines(entry_id);
CREATE INDEX idx_jl_account ON journal_lines(account_id);
