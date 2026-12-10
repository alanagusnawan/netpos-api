-- ============================================================
-- DELIVERY ROUTES (untuk multi-stop delivery)
-- ============================================================
CREATE TABLE delivery_routes (
    id BIGSERIAL PRIMARY KEY,
    route_no VARCHAR(50) UNIQUE NOT NULL,
    route_date DATE NOT NULL,
    driver_id BIGINT REFERENCES users(id),
    vehicle_info VARCHAR(100),

    status VARCHAR(20) DEFAULT 'planned'
        CHECK (status IN ('planned','in_transit','completed','cancelled')),

    total_stops INT DEFAULT 0,
    total_weight NUMERIC(14,3) DEFAULT 0,

    note TEXT,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ
);

CREATE INDEX idx_del_route_date ON delivery_routes(route_date DESC);
CREATE INDEX idx_del_route_driver
    ON delivery_routes(driver_id)
    WHERE status IN ('planned','in_transit');

-- ============================================================
-- DELIVERY STOPS (titik pengiriman per route)
-- ============================================================
CREATE TABLE delivery_stops (
    id BIGSERIAL PRIMARY KEY,
    route_id BIGINT NOT NULL REFERENCES delivery_routes(id) ON DELETE CASCADE,
    transaction_id BIGINT NOT NULL REFERENCES transactions(id),
    sequence INT NOT NULL,

    address_id BIGINT REFERENCES customer_addresses(id),

    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','delivered','failed','skipped')),

    delivered_at TIMESTAMPTZ,
    recipient_name VARCHAR(255),
    recipient_signature_url TEXT,
    note TEXT,

    UNIQUE (route_id, transaction_id)
);

CREATE INDEX idx_del_stop_route
    ON delivery_stops(route_id, sequence);
CREATE INDEX idx_del_stop_tx ON delivery_stops(transaction_id);
