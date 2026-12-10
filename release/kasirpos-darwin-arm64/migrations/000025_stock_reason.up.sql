-- ============================================================
-- STOCK ADJUSTMENT REASONS (alasan koreksi stok terstandar)
-- ============================================================
CREATE TABLE stock_adjustment_reasons (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(20) UNIQUE NOT NULL,
        -- 'DAMAGED','EXPIRED','LOST','THEFT','COUNT_ERROR',
        -- 'FOUND','RETURN_OK','OTHER'
    name VARCHAR(100) NOT NULL,
    direction VARCHAR(20) NOT NULL
        CHECK (direction IN ('increase','decrease','both')),
    requires_approval BOOLEAN DEFAULT FALSE,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Catatan: FK dari stock_movements.reason_id sudah ada sejak 000005
-- tapi FK constraint ditambahkan di sini setelah tabel ini dibuat
ALTER TABLE stock_movements
    ADD CONSTRAINT fk_stock_mov_reason
    FOREIGN KEY (reason_id) REFERENCES stock_adjustment_reasons(id)
    ON DELETE SET NULL;
