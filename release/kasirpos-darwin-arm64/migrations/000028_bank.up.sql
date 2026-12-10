-- ============================================================
-- BANK ACCOUNTS (rekening bank bisnis)
-- ============================================================
CREATE TABLE bank_accounts (
    id BIGSERIAL PRIMARY KEY,
    bank_name VARCHAR(100) NOT NULL,
    account_no VARCHAR(50) NOT NULL,
    account_name VARCHAR(255) NOT NULL,
    branch VARCHAR(100),

    coa_id BIGINT REFERENCES chart_of_accounts(id),
        -- akun kas di bank (misal 1010 untuk BCA, 1020 untuk Mandiri)

    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (bank_name, account_no)
);

-- ============================================================
-- BANK STATEMENTS (mutasi bank untuk rekonsiliasi)
-- ============================================================
CREATE TABLE bank_statements (
    id BIGSERIAL PRIMARY KEY,
    bank_account_id BIGINT NOT NULL REFERENCES bank_accounts(id),
    statement_date DATE NOT NULL,
    description TEXT,
    reference_no VARCHAR(100),

    debit NUMERIC(14,2) DEFAULT 0 CHECK (debit >= 0),      -- uang keluar
    credit NUMERIC(14,2) DEFAULT 0 CHECK (credit >= 0),    -- uang masuk
    balance NUMERIC(14,2),

    is_reconciled BOOLEAN DEFAULT FALSE,

    -- Match ke transaksi internal
    matched_payment_id BIGINT REFERENCES payments(id),
    matched_expense_id BIGINT REFERENCES expenses(id),
    matched_supplier_payment_id BIGINT REFERENCES supplier_payments(id),
    matched_customer_payment_id BIGINT REFERENCES customer_payments(id),

    reconciled_by BIGINT REFERENCES users(id),
    reconciled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_bank_stmt_account
    ON bank_statements(bank_account_id, statement_date DESC);
CREATE INDEX idx_bank_stmt_unreconciled
    ON bank_statements(statement_date)
    WHERE is_reconciled = FALSE;

-- FK dari expenses ke bank_accounts (sekarang bisa)
ALTER TABLE expenses
    ADD CONSTRAINT fk_expenses_bank_account
    FOREIGN KEY (bank_account_id) REFERENCES bank_accounts(id)
    ON DELETE SET NULL;
