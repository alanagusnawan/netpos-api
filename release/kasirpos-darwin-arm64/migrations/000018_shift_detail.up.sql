-- ============================================================
-- SHIFT DENOMINATIONS (pecahan uang saat buka/tutup shift)
-- ============================================================
CREATE TABLE shift_denominations (
    id BIGSERIAL PRIMARY KEY,
    shift_id BIGINT NOT NULL REFERENCES shifts(id) ON DELETE CASCADE,
    phase VARCHAR(10) NOT NULL CHECK (phase IN ('opening','closing')),

    denomination NUMERIC(14,2) NOT NULL,
        -- 100000, 50000, 20000, 10000, 5000, 2000, 1000, 500, 200, 100

    count INT NOT NULL DEFAULT 0,
    subtotal NUMERIC(14,2) GENERATED ALWAYS AS (denomination * count) STORED,

    UNIQUE (shift_id, phase, denomination)
);

CREATE INDEX idx_shift_denom_shift ON shift_denominations(shift_id, phase);

-- ============================================================
-- SHIFT PAYMENT SUMMARY (ringkasan per metode bayar)
-- ============================================================
CREATE TABLE shift_payment_summary (
    id BIGSERIAL PRIMARY KEY,
    shift_id BIGINT NOT NULL REFERENCES shifts(id) ON DELETE CASCADE,
    method payment_method NOT NULL,
    transaction_count INT DEFAULT 0,
    total_amount NUMERIC(14,2) DEFAULT 0,
    UNIQUE (shift_id, method)
);

CREATE INDEX idx_shift_pay_summary_shift
    ON shift_payment_summary(shift_id);
