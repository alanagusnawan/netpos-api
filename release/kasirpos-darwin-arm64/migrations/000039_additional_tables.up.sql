-- ============================================================
-- SEQUENCES (dibuat di sini, di-seed di 000036)
-- ============================================================
CREATE TABLE sequences (
    code VARCHAR(50) PRIMARY KEY,
    prefix VARCHAR(20) NOT NULL,
    next_number BIGINT NOT NULL DEFAULT 1,
    reset_period VARCHAR(20) DEFAULT 'daily'
        CHECK (reset_period IN ('never','daily','monthly','yearly')),
    last_reset_at DATE DEFAULT CURRENT_DATE,
    format_pattern VARCHAR(100) DEFAULT '{prefix}-{date}-{number}',
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- PAYMENT METHODS (master, pakai enum di payments dulu)
-- ============================================================
CREATE TABLE payment_methods (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(30) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    category VARCHAR(20) NOT NULL
        CHECK (category IN ('cash','card','ewallet','transfer','credit')),
    coa_id BIGINT REFERENCES chart_of_accounts(id),
    gateway_fee_percent NUMERIC(5,2) DEFAULT 0,
    requires_reference BOOLEAN DEFAULT FALSE,
    icon_url TEXT,
    sort_order INT DEFAULT 0,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- ERROR LOGS
-- ============================================================
CREATE TABLE error_logs (
    id BIGSERIAL PRIMARY KEY,
    level VARCHAR(20) NOT NULL
        CHECK (level IN ('debug','info','warn','error','fatal')),
    message TEXT NOT NULL,
    stack_trace TEXT,
    context JSONB,
    user_id BIGINT,
    request_id VARCHAR(100),
    endpoint VARCHAR(255),
    method VARCHAR(10),
    ip_address INET,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_error_logs_level
    ON error_logs(level, created_at DESC)
    WHERE level IN ('error','fatal');
CREATE INDEX idx_error_logs_user
    ON error_logs(user_id, created_at DESC)
    WHERE user_id IS NOT NULL;

-- ============================================================
-- BACKUP LOGS
-- ============================================================
CREATE TABLE backup_logs (
    id BIGSERIAL PRIMARY KEY,
    backup_type VARCHAR(20) NOT NULL
        CHECK (backup_type IN ('full','incremental','wal')),
    file_path TEXT,
    file_size BIGINT,
    status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending','running','success','failed')),
    started_at TIMESTAMPTZ DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    duration_seconds INT,
    error_message TEXT,
    checksum VARCHAR(64),
    uploaded_to VARCHAR(50),
    created_by BIGINT REFERENCES users(id)
);

CREATE INDEX idx_backup_logs_status
    ON backup_logs(status, started_at DESC);

-- ============================================================
-- HELD TRANSACTIONS (hold POS untuk multi-customer)
-- ============================================================
CREATE TABLE held_transactions (
    id BIGSERIAL PRIMARY KEY,
    hold_no VARCHAR(50) UNIQUE NOT NULL,
    cashier_id BIGINT NOT NULL REFERENCES users(id),
    store_id BIGINT NOT NULL REFERENCES stores(id),
    warehouse_id BIGINT REFERENCES warehouses(id),
    customer_id BIGINT REFERENCES customers(id),
    label VARCHAR(100),
    cart_data JSONB NOT NULL,
    subtotal NUMERIC(14,2) DEFAULT 0,
    expires_at TIMESTAMPTZ,
    status VARCHAR(20) DEFAULT 'held'
        CHECK (status IN ('held','resumed','expired','voided')),
    resumed_transaction_id BIGINT REFERENCES transactions(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_held_cashier
    ON held_transactions(cashier_id, created_at DESC)
    WHERE status = 'held';

-- ============================================================
-- WAREHOUSE ZONES + RACK LOCATIONS (untuk picking efisien)
-- ============================================================
CREATE TABLE warehouse_zones (
    id BIGSERIAL PRIMARY KEY,
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id) ON DELETE CASCADE,
    code VARCHAR(20) NOT NULL,
    name VARCHAR(100) NOT NULL,
    description TEXT,
    is_active BOOLEAN DEFAULT TRUE,
    UNIQUE (warehouse_id, code)
);

CREATE TABLE rack_locations (
    id BIGSERIAL PRIMARY KEY,
    zone_id BIGINT NOT NULL REFERENCES warehouse_zones(id) ON DELETE CASCADE,
    code VARCHAR(50) NOT NULL,
    barcode VARCHAR(100) UNIQUE,
    aisle VARCHAR(20),
    level VARCHAR(10),
    position VARCHAR(20),
    capacity INT,
    is_active BOOLEAN DEFAULT TRUE,
    UNIQUE (zone_id, code)
);

CREATE TABLE product_locations (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id BIGINT REFERENCES product_variants(id),
    rack_id BIGINT NOT NULL REFERENCES rack_locations(id) ON DELETE CASCADE,
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    is_primary BOOLEAN DEFAULT FALSE,
    UNIQUE (product_id, variant_id, rack_id)
);

-- ============================================================
-- TRANSFER DISCREPANCIES (audit selisih transfer)
-- ============================================================
CREATE TABLE transfer_discrepancies (
    id BIGSERIAL PRIMARY KEY,
    transfer_id BIGINT NOT NULL REFERENCES stock_transfers(id) ON DELETE CASCADE,
    transfer_item_id BIGINT NOT NULL REFERENCES stock_transfer_items(id),
    qty_sent INT NOT NULL,
    qty_received INT NOT NULL,
    difference INT GENERATED ALWAYS AS (qty_sent - qty_received) STORED,
    reason VARCHAR(100),
    resolution VARCHAR(50)
        CHECK (resolution IN ('accepted','investigated','claimed','written_off')),
    resolved_by BIGINT REFERENCES users(id),
    resolved_at TIMESTAMPTZ,
    note TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- NOTIFICATION PREFERENCES
-- ============================================================
CREATE TABLE notification_preferences (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    notification_type VARCHAR(50) NOT NULL,
    channel_in_app BOOLEAN DEFAULT TRUE,
    channel_wa BOOLEAN DEFAULT FALSE,
    channel_email BOOLEAN DEFAULT FALSE,
    channel_push BOOLEAN DEFAULT FALSE,
    quiet_hours_start TIME,
    quiet_hours_end TIME,
    UNIQUE (user_id, notification_type)
);

-- ============================================================
-- FEATURE FLAGS
-- ============================================================
CREATE TABLE feature_flags (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(50) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    description TEXT,
    default_enabled BOOLEAN DEFAULT FALSE,
    rollout_percentage INT DEFAULT 0 CHECK (rollout_percentage BETWEEN 0 AND 100),
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE feature_flag_overrides (
    id BIGSERIAL PRIMARY KEY,
    flag_id BIGINT NOT NULL REFERENCES feature_flags(id) ON DELETE CASCADE,
    store_id BIGINT REFERENCES stores(id),
    user_id BIGINT REFERENCES users(id),
    enabled BOOLEAN NOT NULL,
    UNIQUE (flag_id, store_id, user_id)
);

-- ============================================================
-- ACCOUNT MAPPINGS (konfigurasi akun auto-journal)
-- ============================================================
CREATE TABLE account_mappings (
    id BIGSERIAL PRIMARY KEY,
    event_type VARCHAR(50) NOT NULL,
    debit_account_id BIGINT REFERENCES chart_of_accounts(id),
    credit_account_id BIGINT REFERENCES chart_of_accounts(id),
    condition JSONB,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_acc_map_event
    ON account_mappings(event_type)
    WHERE is_active = TRUE;

-- ============================================================
-- USER PREFERENCES
-- ============================================================
CREATE TABLE user_preferences (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    default_warehouse_id BIGINT REFERENCES warehouses(id),
    default_page VARCHAR(50),
    theme VARCHAR(20) DEFAULT 'light',
    language VARCHAR(10) DEFAULT 'id',
    table_density VARCHAR(10) DEFAULT 'normal',
    sidebar_collapsed BOOLEAN DEFAULT FALSE,
    config JSONB DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (user_id)
);

-- ============================================================
-- RETURN AUTHORIZATIONS
-- ============================================================
CREATE TABLE return_authorizations (
    id BIGSERIAL PRIMARY KEY,
    ra_no VARCHAR(50) UNIQUE NOT NULL,
    transaction_id BIGINT REFERENCES transactions(id),
    customer_id BIGINT NOT NULL REFERENCES customers(id),
    reason TEXT NOT NULL,
    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','approved','rejected','completed')),
    approved_by BIGINT REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    rejected_reason TEXT,
    return_id BIGINT REFERENCES returns(id),
    requested_by BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- SALES TARGETS + COMMISSION
-- ============================================================
CREATE TABLE sales_targets (
    id BIGSERIAL PRIMARY KEY,
    target_year INT NOT NULL,
    target_month INT NOT NULL CHECK (target_month BETWEEN 1 AND 12),
    store_id BIGINT REFERENCES stores(id),
    user_id BIGINT REFERENCES users(id),
    target_amount NUMERIC(14,2) NOT NULL,
    achieved_amount NUMERIC(14,2) DEFAULT 0,
    bonus_amount NUMERIC(14,2) DEFAULT 0,
    UNIQUE (target_year, target_month, store_id, user_id)
);

CREATE TABLE commission_rules (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    type VARCHAR(30) NOT NULL
        CHECK (type IN ('percentage','fixed_per_item','tiered')),
    applies_to VARCHAR(30) DEFAULT 'all'
        CHECK (applies_to IN ('all','kasir','category','product')),
    user_id BIGINT REFERENCES users(id),
    category_id BIGINT REFERENCES categories(id),
    value NUMERIC(14,2) NOT NULL,
    min_transaction_amount NUMERIC(14,2) DEFAULT 0,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE commission_payouts (
    id BIGSERIAL PRIMARY KEY,
    payout_no VARCHAR(50) UNIQUE NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id),
    period_year INT NOT NULL,
    period_month INT NOT NULL,
    total_sales NUMERIC(14,2) DEFAULT 0,
    total_commission NUMERIC(14,2) DEFAULT 0,
    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','paid','cancelled')),
    paid_at TIMESTAMPTZ,
    journal_entry_id BIGINT REFERENCES journal_entries(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- CUSTOMER NOTES (CRM)
-- ============================================================
CREATE TABLE customer_notes (
    id BIGSERIAL PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    note_type VARCHAR(20) DEFAULT 'general'
        CHECK (note_type IN ('general','call','visit','complaint','special_instruction')),
    content TEXT NOT NULL,
    follow_up_date DATE,
    is_resolved BOOLEAN DEFAULT FALSE,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_cust_notes_customer
    ON customer_notes(customer_id, created_at DESC);

-- ============================================================
-- DOCUMENT SEQUENCES (format custom per dokumen Indonesia)
-- ============================================================
CREATE TABLE document_sequences (
    id BIGSERIAL PRIMARY KEY,
    document_type VARCHAR(50) NOT NULL UNIQUE,
    prefix VARCHAR(20),
    next_number BIGINT DEFAULT 1,
    format_pattern VARCHAR(100),
    reset_period VARCHAR(20) DEFAULT 'yearly',
    last_reset_at DATE DEFAULT CURRENT_DATE,
    is_active BOOLEAN DEFAULT TRUE
);

-- ============================================================
-- QUICK CASH BUTTONS (UX POS)
-- ============================================================
CREATE TABLE quick_cash_buttons (
    id BIGSERIAL PRIMARY KEY,
    store_id BIGINT NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    label VARCHAR(20) NOT NULL,
    amount NUMERIC(14,2) NOT NULL,
    sort_order INT DEFAULT 0,
    is_active BOOLEAN DEFAULT TRUE,
    UNIQUE (store_id, amount)
);

-- ============================================================
-- SUPPLIER CONTACTS (multi PIC)
-- ============================================================
CREATE TABLE supplier_contacts (
    id BIGSERIAL PRIMARY KEY,
    supplier_id BIGINT NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    position VARCHAR(100),
    phone VARCHAR(20),
    email VARCHAR(255),
    is_primary BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);
