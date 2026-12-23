CREATE TABLE IF NOT EXISTS shift_cash_movements (
    id BIGSERIAL PRIMARY KEY,
    shift_id BIGINT NOT NULL REFERENCES shifts(id) ON DELETE CASCADE,
    type VARCHAR(10) NOT NULL CHECK (type IN ('in', 'out')),
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    reason TEXT,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_shift_cash_movements_shift
    ON shift_cash_movements(shift_id, created_at DESC);
