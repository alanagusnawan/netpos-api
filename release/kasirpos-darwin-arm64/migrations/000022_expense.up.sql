-- ============================================================
-- EXPENSE CATEGORIES (kategori beban)
-- ============================================================
CREATE TABLE expense_categories (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(20) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    account_id BIGINT REFERENCES chart_of_accounts(id),
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- EXPENSES (pengeluaran operasional)
-- ============================================================
CREATE TABLE expenses (
    id BIGSERIAL PRIMARY KEY,
    expense_no VARCHAR(50) UNIQUE NOT NULL,
    expense_date DATE NOT NULL,
    category_id BIGINT NOT NULL REFERENCES expense_categories(id),
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    tax_amount NUMERIC(14,2) DEFAULT 0,

    payment_method payment_method NOT NULL,
    bank_account_id BIGINT,                        -- relasi ke bank_accounts
    warehouse_id BIGINT REFERENCES warehouses(id),
    supplier_id BIGINT REFERENCES suppliers(id),

    description TEXT,
    receipt_url TEXT,                              -- bukti pembayaran

    journal_entry_id BIGINT REFERENCES journal_entries(id),

    status VARCHAR(20) DEFAULT 'posted'
        CHECK (status IN ('draft','posted','void')),
    void_reason TEXT,
    voided_at TIMESTAMPTZ,
    voided_by BIGINT REFERENCES users(id),

    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_expenses_date ON expenses(expense_date DESC);
CREATE INDEX idx_expenses_category
    ON expenses(category_id, expense_date DESC);
CREATE INDEX idx_expenses_status
    ON expenses(status)
    WHERE status = 'posted';

-- ============================================================
-- RECURRING EXPENSES (beban berulang: gaji, sewa, listrik)
-- ============================================================
CREATE TABLE recurring_expenses (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    category_id BIGINT NOT NULL REFERENCES expense_categories(id),
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),

    frequency VARCHAR(20) NOT NULL
        CHECK (frequency IN ('daily','weekly','monthly','quarterly','yearly')),
    day_of_month INT,

    start_date DATE NOT NULL,
    end_date DATE,

    payment_method payment_method NOT NULL,
    warehouse_id BIGINT REFERENCES warehouses(id),

    is_active BOOLEAN DEFAULT TRUE,
    last_generated_at TIMESTAMPTZ,
    next_generate_at TIMESTAMPTZ,

    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_recurring_exp_next
    ON recurring_expenses(next_generate_at)
    WHERE is_active = TRUE;
