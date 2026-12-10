-- ============================================================
-- OPNAME SCHEDULES (jadwal opname rutin)
-- ============================================================
CREATE TABLE opname_schedules (
    id BIGSERIAL PRIMARY KEY,
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    name VARCHAR(100) NOT NULL,
    frequency VARCHAR(20) NOT NULL
        CHECK (frequency IN ('weekly','monthly','quarterly','yearly')),
    day_of_week INT,
    day_of_month INT,
    category_id BIGINT REFERENCES categories(id),
    is_active BOOLEAN DEFAULT TRUE,
    last_run_at TIMESTAMPTZ,
    next_run_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_opname_sched_next
    ON opname_schedules(next_run_at)
    WHERE is_active = TRUE;

-- ============================================================
-- STOCK TRANSFER TEMPLATES (template transfer rutin)
-- ============================================================
CREATE TABLE stock_transfer_templates (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    from_warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    to_warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),
    is_active BOOLEAN DEFAULT TRUE,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE stock_transfer_template_items (
    id BIGSERIAL PRIMARY KEY,
    template_id BIGINT NOT NULL REFERENCES stock_transfer_templates(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    default_qty INT NOT NULL CHECK (default_qty > 0)
);

-- ============================================================
-- SUPPLIER CONTRACTS (kontrak harga dengan supplier)
-- ============================================================
CREATE TABLE supplier_contracts (
    id BIGSERIAL PRIMARY KEY,
    contract_no VARCHAR(50) UNIQUE NOT NULL,
    supplier_id BIGINT NOT NULL REFERENCES suppliers(id),
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    min_order_value NUMERIC(14,2) DEFAULT 0,
    payment_terms_days INT DEFAULT 30,
    document_url TEXT,
    status VARCHAR(20) DEFAULT 'active'
        CHECK (status IN ('draft','active','expired','terminated')),
    note TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE supplier_contract_items (
    id BIGSERIAL PRIMARY KEY,
    contract_id BIGINT NOT NULL REFERENCES supplier_contracts(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    contract_price NUMERIC(14,2) NOT NULL,
    min_qty INT DEFAULT 1,
    max_qty INT
);

-- ============================================================
-- CUSTOMER ORDER TEMPLATES (template order langganan)
-- ============================================================
CREATE TABLE customer_order_templates (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    warehouse_id BIGINT REFERENCES warehouses(id),
    is_active BOOLEAN DEFAULT TRUE,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE customer_order_template_items (
    id BIGSERIAL PRIMARY KEY,
    template_id BIGINT NOT NULL REFERENCES customer_order_templates(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    default_qty INT NOT NULL CHECK (default_qty > 0)
);

-- ============================================================
-- REPACKING LOGS (pecah bulk → satuan kecil)
-- ============================================================
CREATE TABLE repacking_logs (
    id BIGSERIAL PRIMARY KEY,
    repack_no VARCHAR(50) UNIQUE NOT NULL,
    repack_date DATE NOT NULL DEFAULT CURRENT_DATE,
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),

    source_product_id BIGINT NOT NULL REFERENCES products(id),
    source_variant_id BIGINT REFERENCES product_variants(id),
    source_batch_id BIGINT REFERENCES product_batches(id),
    source_qty NUMERIC(14,3) NOT NULL CHECK (source_qty > 0),
    source_unit_id BIGINT REFERENCES units(id),

    target_product_id BIGINT NOT NULL REFERENCES products(id),
    target_variant_id BIGINT REFERENCES product_variants(id),
    target_batch_id BIGINT REFERENCES product_batches(id),
    target_qty NUMERIC(14,3) NOT NULL CHECK (target_qty > 0),
    target_unit_id BIGINT REFERENCES units(id),

    waste_qty NUMERIC(14,3) DEFAULT 0,
    conversion_factor NUMERIC(14,4) NOT NULL CHECK (conversion_factor > 0),
    cost_per_unit NUMERIC(14,2) DEFAULT 0,

    journal_entry_id BIGINT REFERENCES journal_entries(id),
    note TEXT,
    status VARCHAR(20) DEFAULT 'posted'
        CHECK (status IN ('draft','posted','void')),
    void_reason TEXT,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_repack_date ON repacking_logs(repack_date DESC);

-- ============================================================
-- BUSINESS HOURS (jam operasional toko)
-- ============================================================
CREATE TABLE business_hours (
    id BIGSERIAL PRIMARY KEY,
    store_id BIGINT NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    day_of_week INT NOT NULL CHECK (day_of_week BETWEEN 1 AND 7),
    open_time TIME,
    close_time TIME,
    is_closed BOOLEAN DEFAULT FALSE,
    is_24_hours BOOLEAN DEFAULT FALSE,
    UNIQUE (store_id, day_of_week)
);

-- ============================================================
-- HOLIDAYS (hari libur)
-- ============================================================
CREATE TABLE holidays (
    id BIGSERIAL PRIMARY KEY,
    holiday_date DATE NOT NULL,
    name VARCHAR(255) NOT NULL,
    type VARCHAR(20) NOT NULL DEFAULT 'national'
        CHECK (type IN ('national','store','regional')),
    store_id BIGINT REFERENCES stores(id),
    is_recurring BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_holidays_date ON holidays(holiday_date);
CREATE INDEX idx_holidays_store
    ON holidays(store_id)
    WHERE store_id IS NOT NULL;

-- ============================================================
-- PRINT TEMPLATES (template struk/invoice)
-- ============================================================
CREATE TABLE print_templates (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(50) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    type VARCHAR(20) NOT NULL
        CHECK (type IN ('receipt','invoice','po','delivery_note','report')),
    template_content TEXT NOT NULL,
    paper_size VARCHAR(20) DEFAULT 'thermal_80mm'
        CHECK (paper_size IN ('thermal_58mm','thermal_80mm','a4','a5')),
    is_default BOOLEAN DEFAULT FALSE,
    is_active BOOLEAN DEFAULT TRUE,
    store_id BIGINT REFERENCES stores(id),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE barcode_templates (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(50) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    template_content TEXT NOT NULL,
    width_mm NUMERIC(5,2),
    height_mm NUMERIC(5,2),
    barcode_type VARCHAR(20) DEFAULT 'CODE128'
        CHECK (barcode_type IN ('CODE128','EAN13','EAN8','QR')),
    is_default BOOLEAN DEFAULT FALSE,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- PRODUCT RECALLS (recall produk dari supplier)
-- ============================================================
CREATE TABLE product_recalls (
    id BIGSERIAL PRIMARY KEY,
    recall_no VARCHAR(50) UNIQUE NOT NULL,
    product_id BIGINT NOT NULL REFERENCES products(id),
    variant_id BIGINT REFERENCES product_variants(id),
    batch_id BIGINT REFERENCES product_batches(id),
    supplier_id BIGINT REFERENCES suppliers(id),
    reason TEXT NOT NULL,
    recall_date DATE NOT NULL DEFAULT CURRENT_DATE,
    recalled_qty INT,
    refunded_qty INT DEFAULT 0,
    status VARCHAR(20) DEFAULT 'open'
        CHECK (status IN ('open','in_progress','completed','cancelled')),
    initiated_by BIGINT REFERENCES users(id),
    completed_at TIMESTAMPTZ,
    note TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE product_recall_customers (
    id BIGSERIAL PRIMARY KEY,
    recall_id BIGINT NOT NULL REFERENCES product_recalls(id) ON DELETE CASCADE,
    customer_id BIGINT NOT NULL REFERENCES customers(id),
    transaction_id BIGINT REFERENCES transactions(id),
    transaction_item_id BIGINT REFERENCES transaction_items(id),
    qty INT NOT NULL,
    contacted_at TIMESTAMPTZ,
    contacted_by BIGINT REFERENCES users(id),
    refunded_at TIMESTAMPTZ,
    refunded_amount NUMERIC(14,2) DEFAULT 0,
    return_id BIGINT REFERENCES returns(id),
    note TEXT,
    UNIQUE (recall_id, transaction_item_id)
);

-- ============================================================
-- CUSTOMER SEGMENTS (segmentasi pelanggan untuk marketing)
-- ============================================================
CREATE TABLE customer_segments (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    description TEXT,
    type VARCHAR(20) NOT NULL DEFAULT 'static'
        CHECK (type IN ('static','dynamic')),
    rules JSONB,
    color VARCHAR(20),
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE customer_segment_members (
    id BIGSERIAL PRIMARY KEY,
    segment_id BIGINT NOT NULL REFERENCES customer_segments(id) ON DELETE CASCADE,
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    added_at TIMESTAMPTZ DEFAULT NOW(),
    added_by BIGINT REFERENCES users(id),
    UNIQUE (segment_id, customer_id)
);

-- ============================================================
-- WEBHOOKS (integrasi eksternal)
-- ============================================================
CREATE TABLE webhook_endpoints (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    url TEXT NOT NULL,
    event_types TEXT[] NOT NULL,
    secret_key VARCHAR(100),
    headers JSONB DEFAULT '{}'::jsonb,
    is_active BOOLEAN DEFAULT TRUE,
    failure_count INT DEFAULT 0,
    last_failure_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE webhook_logs (
    id BIGSERIAL PRIMARY KEY,
    endpoint_id BIGINT NOT NULL REFERENCES webhook_endpoints(id) ON DELETE CASCADE,
    event_type VARCHAR(100) NOT NULL,
    payload JSONB NOT NULL,
    response_status INT,
    response_body TEXT,
    attempts INT DEFAULT 0,
    max_attempts INT DEFAULT 5,
    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','sent','failed','retrying','abandoned')),
    sent_at TIMESTAMPTZ,
    next_retry_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_webhook_logs_pending
    ON webhook_logs(next_retry_at)
    WHERE status IN ('pending','retrying');

-- ============================================================
-- CONSENT LOGS (UU PDP compliance)
-- ============================================================
CREATE TABLE consent_logs (
    id BIGSERIAL PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    consent_type VARCHAR(50) NOT NULL,
        -- 'marketing_wa','marketing_email','data_sharing','loyalty_program'
    granted BOOLEAN NOT NULL,
    ip_address INET,
    user_agent TEXT,
    source VARCHAR(50),          -- 'web','pos','wa_bot','manual'
    document_url TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_consent_customer
    ON consent_logs(customer_id, consent_type, created_at DESC);

-- ============================================================
-- UX TABLES (favorit, recent search, dashboard widgets)
-- ============================================================
CREATE TABLE user_favorite_products (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    sort_order INT DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (user_id, product_id)
);

CREATE TABLE user_recent_searches (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    keyword VARCHAR(255) NOT NULL,
    result_count INT,
    searched_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_recent_search_user
    ON user_recent_searches(user_id, searched_at DESC);

CREATE TABLE dashboard_widgets (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    widget_code VARCHAR(50) NOT NULL,
    position INT DEFAULT 0,
    size VARCHAR(20) DEFAULT 'medium'
        CHECK (size IN ('small','medium','large','full')),
    config JSONB DEFAULT '{}'::jsonb,
    is_visible BOOLEAN DEFAULT TRUE,
    UNIQUE (user_id, widget_code)
);

-- ============================================================
-- JOB QUEUE (background jobs tanpa Redis)
-- ============================================================
CREATE TABLE job_queue (
    id BIGSERIAL PRIMARY KEY,
    job_type VARCHAR(100) NOT NULL,
        -- 'generate_invoice_pdf','generate_report','send_wa_link',
        -- 'sync_stock','process_image','refresh_mv'
    payload JSONB NOT NULL,
    priority INT DEFAULT 5,                -- 1=tinggi, 10=rendah
    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','running','completed','failed','cancelled')),
    attempts INT DEFAULT 0,
    max_attempts INT DEFAULT 3,
    scheduled_at TIMESTAMPTZ DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    error_message TEXT,
    result JSONB,
    locked_by VARCHAR(100),
    locked_until TIMESTAMPTZ,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_job_queue_pending
    ON job_queue(priority, scheduled_at)
    WHERE status = 'pending';
CREATE INDEX idx_job_queue_running
    ON job_queue(locked_until)
    WHERE status = 'running';

-- ============================================================
-- SCHEDULED REPORTS
-- ============================================================
CREATE TABLE scheduled_reports (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    report_code VARCHAR(50) NOT NULL,
    frequency VARCHAR(20) NOT NULL
        CHECK (frequency IN ('daily','weekly','monthly')),
    day_of_week INT,
    day_of_month INT,
    send_time TIME NOT NULL,
    recipients JSONB NOT NULL,
    format VARCHAR(20) DEFAULT 'pdf'
        CHECK (format IN ('pdf','excel','csv')),
    is_active BOOLEAN DEFAULT TRUE,
    last_sent_at TIMESTAMPTZ,
    next_send_at TIMESTAMPTZ,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_sched_reports_next
    ON scheduled_reports(next_send_at)
    WHERE is_active = TRUE;

-- ============================================================
-- HEALTH CHECKS (monitoring)
-- ============================================================
CREATE TABLE health_checks (
    id BIGSERIAL PRIMARY KEY,
    check_type VARCHAR(50) NOT NULL,
    metric_value NUMERIC(14,2),
    threshold_warning NUMERIC(14,2),
    threshold_critical NUMERIC(14,2),
    status VARCHAR(20) NOT NULL
        CHECK (status IN ('ok','warning','critical','failed')),
    details JSONB,
    checked_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_health_type
    ON health_checks(check_type, checked_at DESC);
CREATE INDEX idx_health_alert
    ON health_checks(checked_at)
    WHERE status IN ('warning','critical','failed');

-- ============================================================
-- CAMPAIGNS (marketing broadcast)
-- ============================================================
CREATE TABLE campaigns (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    type VARCHAR(20) NOT NULL
        CHECK (type IN ('wa_broadcast','sms','email','push')),
    target_segment_id BIGINT REFERENCES customer_segments(id),
    template_code VARCHAR(50),
    content TEXT,
    scheduled_at TIMESTAMPTZ,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    status VARCHAR(20) DEFAULT 'draft'
        CHECK (status IN ('draft','scheduled','running','paused','completed','cancelled')),
    total_recipients INT DEFAULT 0,
    total_sent INT DEFAULT 0,
    total_delivered INT DEFAULT 0,
    total_clicked INT DEFAULT 0,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE campaign_recipients (
    id BIGSERIAL PRIMARY KEY,
    campaign_id BIGINT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    customer_id BIGINT NOT NULL REFERENCES customers(id),
    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','sent','delivered','failed','clicked')),
    sent_at TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ,
    clicked_at TIMESTAMPTZ,
    error_message TEXT,
    UNIQUE (campaign_id, customer_id)
);

CREATE INDEX idx_camp_recip_status
    ON campaign_recipients(campaign_id, status);
