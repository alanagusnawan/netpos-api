-- ============================================================
-- STOCK ADJUSTMENT REQUESTS (approval workflow)
-- ============================================================
CREATE TABLE stock_adjustment_requests (
    id BIGSERIAL PRIMARY KEY,
    request_no VARCHAR(50) UNIQUE NOT NULL,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    reason_id BIGINT NOT NULL REFERENCES stock_adjustment_reasons(id),

    current_qty INT NOT NULL,
    requested_qty INT NOT NULL,
    difference INT GENERATED ALWAYS AS (requested_qty - current_qty) STORED,

    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','approved','rejected','executed')),

    requested_by BIGINT NOT NULL REFERENCES users(id),
    approved_by BIGINT REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    rejection_reason TEXT,
    executed_at TIMESTAMPTZ,
    note TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_sar_status
    ON stock_adjustment_requests(status)
    WHERE status = 'pending';
CREATE INDEX idx_sar_product
    ON stock_adjustment_requests(product_id, warehouse_id);

-- ============================================================
-- PRICE CHANGE REQUESTS
-- ============================================================
CREATE TABLE price_change_requests (
    id BIGSERIAL PRIMARY KEY,
    request_no VARCHAR(50) UNIQUE NOT NULL,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    field_name VARCHAR(30) NOT NULL
        CHECK (field_name IN ('price','cost','member_price','wholesale_price')),
    old_value NUMERIC(14,2),
    new_value NUMERIC(14,2) NOT NULL,
    reason TEXT,
    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','approved','rejected','executed')),
    requested_by BIGINT NOT NULL REFERENCES users(id),
    approved_by BIGINT REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    rejection_reason TEXT,
    executed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- COMPANY PROFILE (legal, NPWP)
-- ============================================================
CREATE TABLE company_profile (
    id BIGSERIAL PRIMARY KEY,
    legal_name VARCHAR(255) NOT NULL,
    npwp VARCHAR(20),
    address TEXT,
    phone VARCHAR(50),
    email VARCHAR(255),
    tax_office VARCHAR(100),
    pkp_status BOOLEAN DEFAULT FALSE,
    pkp_date DATE,
    logo_url TEXT,
    website VARCHAR(255),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- USER LOGIN HISTORY
-- ============================================================
CREATE TABLE user_login_history (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id UUID,
    ip_address INET,
    user_agent TEXT,
    device_info JSONB,
    login_at TIMESTAMPTZ DEFAULT NOW(),
    logout_at TIMESTAMPTZ,
    logout_reason VARCHAR(50)
);

CREATE INDEX idx_login_hist_user
    ON user_login_history(user_id, login_at DESC);

-- ============================================================
-- SCHEDULED JOB RUNS
-- ============================================================
CREATE TABLE scheduled_job_runs (
    id BIGSERIAL PRIMARY KEY,
    job_code VARCHAR(50) NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    status VARCHAR(20) NOT NULL
        CHECK (status IN ('success','failed','timeout','running')),
    result JSONB,
    error_message TEXT,
    duration_ms INT
);

CREATE INDEX idx_sched_runs_job
    ON scheduled_job_runs(job_code, started_at DESC);

-- ============================================================
-- DATA REQUESTS (UU PDP compliance)
-- ============================================================
CREATE TABLE data_requests (
    id BIGSERIAL PRIMARY KEY,
    request_no VARCHAR(50) UNIQUE NOT NULL,
    customer_id BIGINT REFERENCES customers(id),
    request_type VARCHAR(30) NOT NULL
        CHECK (request_type IN ('export','deletion','rectification')),
    reason TEXT,
    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','processing','completed','rejected')),
    file_url TEXT,
    processed_by BIGINT REFERENCES users(id),
    processed_at TIMESTAMPTZ,
    rejection_reason TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- DAILY STOCK SNAPSHOTS
-- ============================================================
CREATE TABLE daily_stock_snapshots (
    id BIGSERIAL PRIMARY KEY,
    snapshot_date DATE NOT NULL,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    qty INT NOT NULL,
    qty_value NUMERIC(14,2),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (snapshot_date, product_id, variant_id, warehouse_id)
);

CREATE INDEX idx_snapshots_date ON daily_stock_snapshots(snapshot_date DESC);

-- ============================================================
-- NOTIFICATION BATCHES
-- ============================================================
CREATE TABLE notification_batches (
    id BIGSERIAL PRIMARY KEY,
    batch_no VARCHAR(50) UNIQUE NOT NULL,
    channel VARCHAR(20) NOT NULL
        CHECK (channel IN ('wa_link','email','sms','push')),
    template_code VARCHAR(50),
    total_recipients INT DEFAULT 0,
    total_sent INT DEFAULT 0,
    total_failed INT DEFAULT 0,
    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','running','completed','failed')),
    scheduled_at TIMESTAMPTZ,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- NOTIFICATIONS ACKNOWLEDGMENT
-- ============================================================
ALTER TABLE notifications
    ADD COLUMN IF NOT EXISTS acknowledged_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS acknowledged_by BIGINT REFERENCES users(id);
