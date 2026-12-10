-- ============================================================
-- CART RESERVATIONS (reservasi stok sementara di keranjang kasir)
-- Anti race condition: gunakan FOR UPDATE di function add_to_cart
-- ============================================================
CREATE TABLE cart_reservations (
    id BIGSERIAL PRIMARY KEY,
    session_id UUID NOT NULL,                    -- 1 sesi kasir (bisa multi-cart)
    cashier_id BIGINT NOT NULL REFERENCES users(id),
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),

    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    batch_id BIGINT REFERENCES product_batches(id),

    qty INT NOT NULL CHECK (qty > 0),

    status VARCHAR(20) NOT NULL DEFAULT 'active'
        CHECK (status IN ('active','converted','released')),

    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '30 minutes'),

    converted_transaction_id BIGINT REFERENCES transactions(id),
    converted_at TIMESTAMPTZ,
    released_at TIMESTAMPTZ,
    released_reason VARCHAR(50),
        -- 'expired','cancelled','converted'

    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_cart_res_session
    ON cart_reservations(session_id)
    WHERE status = 'active';
CREATE INDEX idx_cart_res_expiry
    ON cart_reservations(expires_at)
    WHERE status = 'active';
CREATE INDEX idx_cart_res_product_wh
    ON cart_reservations(product_id, warehouse_id)
    WHERE status = 'active';
CREATE INDEX idx_cart_res_cashier
    ON cart_reservations(cashier_id)
    WHERE status = 'active';
