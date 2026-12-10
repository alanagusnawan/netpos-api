-- ============================================================
-- FISCAL PERIODS (tutup buku bulanan)
-- ============================================================
CREATE TABLE fiscal_periods (
    id BIGSERIAL PRIMARY KEY,
    period_year INT NOT NULL,
    period_month INT NOT NULL CHECK (period_month BETWEEN 1 AND 12),
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,

    status VARCHAR(20) NOT NULL DEFAULT 'open'
        CHECK (status IN ('open','closing','closed')),

    closed_at TIMESTAMPTZ,
    closed_by BIGINT REFERENCES users(id),
    note TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW(),

    UNIQUE (period_year, period_month),
    CONSTRAINT chk_fiscal_dates CHECK (start_date <= end_date)
);

CREATE INDEX idx_fp_status
    ON fiscal_periods(status)
    WHERE status != 'closed';

-- ============================================================
-- FISCAL PERIOD BALANCES (snapshot saldo akhir periode)
-- ============================================================
CREATE TABLE fiscal_period_balances (
    id BIGSERIAL PRIMARY KEY,
    period_id BIGINT NOT NULL REFERENCES fiscal_periods(id) ON DELETE CASCADE,
    account_id BIGINT NOT NULL REFERENCES chart_of_accounts(id),

    opening_debit NUMERIC(14,2) DEFAULT 0,
    opening_credit NUMERIC(14,2) DEFAULT 0,
    period_debit NUMERIC(14,2) DEFAULT 0,
    period_credit NUMERIC(14,2) DEFAULT 0,
    closing_debit NUMERIC(14,2) DEFAULT 0,
    closing_credit NUMERIC(14,2) DEFAULT 0,

    UNIQUE (period_id, account_id)
);

CREATE INDEX idx_fpb_account ON fiscal_period_balances(account_id);

-- ============================================================
-- OPENING BALANCES (saldo awal saat migrasi dari sistem lama)
-- ============================================================
CREATE TABLE opening_balances (
    id BIGSERIAL PRIMARY KEY,
    account_id BIGINT NOT NULL REFERENCES chart_of_accounts(id),
    balance_date DATE NOT NULL,
    debit NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (debit >= 0),
    credit NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (credit >= 0),
    journal_entry_id BIGINT REFERENCES journal_entries(id),
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW(),

    UNIQUE (account_id, balance_date),
    CONSTRAINT chk_ob_debit_credit
        CHECK ((debit > 0 AND credit = 0) OR (debit = 0 AND credit > 0))
);

-- ============================================================
-- TRIGGER: prevent posting ke periode closed
-- ============================================================
CREATE OR REPLACE FUNCTION prevent_posting_closed_period()
RETURNS TRIGGER AS $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM fiscal_periods
        WHERE NEW.entry_date BETWEEN start_date AND end_date
          AND status = 'closed'
    ) THEN
        RAISE EXCEPTION 'Periode % sudah ditutup, tidak bisa posting jurnal', NEW.entry_date;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_prevent_posting_closed
    BEFORE INSERT OR UPDATE ON journal_entries
    FOR EACH ROW EXECUTE FUNCTION prevent_posting_closed_period();
