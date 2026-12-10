-- ============================================================
-- WORKER HEARTBEATS
-- ============================================================
CREATE TABLE worker_heartbeats (
    id BIGSERIAL PRIMARY KEY,
    worker_id VARCHAR(100) UNIQUE NOT NULL,
    worker_type VARCHAR(50) NOT NULL
        CHECK (worker_type IN ('job_worker','scheduler','notification','sync','report')),
    last_heartbeat_at TIMESTAMPTZ DEFAULT NOW(),
    status VARCHAR(20) DEFAULT 'active'
        CHECK (status IN ('active','dead','stopped')),
    metadata JSONB DEFAULT '{}'::jsonb,
    started_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_worker_heartbeat_active
    ON worker_heartbeats(last_heartbeat_at)
    WHERE status = 'active';

-- ============================================================
-- RECOVER STUCK JOBS
-- ============================================================
CREATE OR REPLACE FUNCTION recover_stuck_jobs()
RETURNS INT AS $$
DECLARE v_count INT;
BEGIN
    UPDATE job_queue
    SET status = 'pending',
        locked_by = NULL,
        locked_until = NULL,
        scheduled_at = NOW() + INTERVAL '1 minute'
    WHERE status = 'running' AND locked_until < NOW();
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN v_count;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- MARK DEAD WORKERS
-- ============================================================
CREATE OR REPLACE FUNCTION mark_dead_workers()
RETURNS INT AS $$
DECLARE v_count INT;
BEGIN
    UPDATE worker_heartbeats
    SET status = 'dead'
    WHERE status = 'active'
      AND last_heartbeat_at < NOW() - INTERVAL '2 minutes';
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN v_count;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- REPORT FUNCTIONS
-- ============================================================
-- 1. Sales by Cashier
CREATE OR REPLACE FUNCTION report_sales_by_cashier(
    p_date_from DATE,
    p_date_to DATE
)
RETURNS TABLE (
    cashier_id BIGINT,
    cashier_name TEXT,
    total_transactions BIGINT,
    total_sales NUMERIC,
    avg_transaction NUMERIC
) AS $$
BEGIN
    RETURN QUERY
    SELECT
        t.cashier_id,
        u.name::TEXT,
        COUNT(t.id)::BIGINT,
        SUM(t.total),
        ROUND(AVG(t.total), 2)
    FROM transactions t
    JOIN users u ON u.id = t.cashier_id
    WHERE t.status = 'completed'
      AND t.created_at::date BETWEEN p_date_from AND p_date_to
    GROUP BY t.cashier_id, u.name
    ORDER BY SUM(t.total) DESC;
END;
$$ LANGUAGE plpgsql STABLE;

-- 2. Profit Loss
CREATE OR REPLACE FUNCTION report_profit_loss(
    p_date_from DATE,
    p_date_to DATE
)
RETURNS TABLE (
    account_type VARCHAR,
    account_code VARCHAR,
    account_name VARCHAR,
    amount NUMERIC
) AS $$
BEGIN
    RETURN QUERY
    SELECT
        coa.account_type::VARCHAR,
        coa.account_code::VARCHAR,
        coa.account_name::VARCHAR,
        CASE
            WHEN coa.account_type = 'revenue' THEN
                COALESCE(SUM(jl.credit), 0) - COALESCE(SUM(jl.debit), 0)
            WHEN coa.account_type = 'expense' THEN
                COALESCE(SUM(jl.debit), 0) - COALESCE(SUM(jl.credit), 0)
            ELSE 0
        END
    FROM chart_of_accounts coa
    LEFT JOIN journal_lines jl ON jl.account_id = coa.id
    LEFT JOIN journal_entries je ON je.id = jl.entry_id
        AND je.is_posted = TRUE
        AND je.entry_date BETWEEN p_date_from AND p_date_to
    WHERE coa.account_type IN ('revenue','expense')
      AND coa.is_header = FALSE
    GROUP BY coa.id, coa.account_type, coa.account_code, coa.account_name
    ORDER BY coa.account_type, coa.account_code;
END;
$$ LANGUAGE plpgsql STABLE;

-- 3. Stock Alerts
CREATE OR REPLACE FUNCTION report_stock_alerts()
RETURNS TABLE (
    alert_type VARCHAR,
    product_id BIGINT,
    product_name TEXT,
    warehouse_id BIGINT,
    warehouse_name TEXT,
    qty INT,
    threshold INT,
    extra_info TEXT
) AS $$
BEGIN
    RETURN QUERY
    SELECT
        'low_stock'::VARCHAR,
        p.id,
        p.name::TEXT,
        w.id,
        w.name::TEXT,
        i.stock,
        p.low_stock_threshold,
        'Available: ' || (i.stock - i.reserved)::TEXT
    FROM inventory i
    JOIN products p ON p.id = i.product_id
    JOIN warehouses w ON w.id = i.warehouse_id
    WHERE p.track_stock = TRUE
      AND p.deleted_at IS NULL
      AND i.stock <= p.low_stock_threshold
    UNION ALL
    SELECT
        'expiring_batch'::VARCHAR,
        p.id,
        p.name::TEXT,
        b.warehouse_id,
        w.name::TEXT,
        b.qty_remaining,
        NULL,
        'Batch ' || b.batch_no || ' exp: ' || b.expired_date::TEXT
    FROM product_batches b
    JOIN products p ON p.id = b.product_id
    JOIN warehouses w ON w.id = b.warehouse_id
    WHERE b.status = 'active'
      AND b.qty_remaining > 0
      AND b.expired_date <= CURRENT_DATE + INTERVAL '30 days';
END;
$$ LANGUAGE plpgsql STABLE;

-- 4. AR Aging
CREATE OR REPLACE FUNCTION report_ar_aging()
RETURNS TABLE (
    customer_id BIGINT,
    customer_name TEXT,
    phone VARCHAR,
    current_amount NUMERIC,
    days_1_30 NUMERIC,
    days_31_60 NUMERIC,
    days_61_90 NUMERIC,
    over_90 NUMERIC,
    total_debt NUMERIC
) AS $$
BEGIN
    RETURN QUERY
    SELECT
        c.id,
        c.name::TEXT,
        c.phone,
        COALESCE(SUM(CASE WHEN CURRENT_DATE - t.due_date <= 0 THEN t.total - t.paid_amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN CURRENT_DATE - t.due_date BETWEEN 1 AND 30 THEN t.total - t.paid_amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN CURRENT_DATE - t.due_date BETWEEN 31 AND 60 THEN t.total - t.paid_amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN CURRENT_DATE - t.due_date BETWEEN 61 AND 90 THEN t.total - t.paid_amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN CURRENT_DATE - t.due_date > 90 THEN t.total - t.paid_amount ELSE 0 END), 0),
        COALESCE(SUM(t.total - t.paid_amount), 0)
    FROM customers c
    LEFT JOIN transactions t ON t.customer_id = c.id
        AND t.payment_type = 'tempo'
        AND t.payment_status != 'paid'
        AND t.status = 'completed'
    WHERE c.current_debt > 0
    GROUP BY c.id, c.name, c.phone
    HAVING COALESCE(SUM(t.total - t.paid_amount), 0) > 0
    ORDER BY total_debt DESC;
END;
$$ LANGUAGE plpgsql STABLE;

-- 5. AP Aging
CREATE OR REPLACE FUNCTION report_ap_aging()
RETURNS TABLE (
    supplier_id BIGINT,
    supplier_name TEXT,
    phone VARCHAR,
    current_amount NUMERIC,
    days_1_30 NUMERIC,
    days_31_60 NUMERIC,
    over_60 NUMERIC,
    total_debt NUMERIC
) AS $$
BEGIN
    RETURN QUERY
    SELECT
        s.id,
        s.name::TEXT,
        s.phone,
        COALESCE(SUM(CASE WHEN CURRENT_DATE - po.order_date <= s.payment_terms_days THEN po.total - po.paid_amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN CURRENT_DATE - po.order_date - s.payment_terms_days BETWEEN 1 AND 30 THEN po.total - po.paid_amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN CURRENT_DATE - po.order_date - s.payment_terms_days BETWEEN 31 AND 60 THEN po.total - po.paid_amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN CURRENT_DATE - po.order_date - s.payment_terms_days > 60 THEN po.total - po.paid_amount ELSE 0 END), 0),
        COALESCE(SUM(po.total - po.paid_amount), 0)
    FROM suppliers s
    LEFT JOIN purchase_orders po ON po.supplier_id = s.id
        AND po.status IN ('received','partial_received')
        AND po.total > po.paid_amount
    GROUP BY s.id, s.name, s.phone, s.payment_terms_days
    HAVING COALESCE(SUM(po.total - po.paid_amount), 0) > 0
    ORDER BY total_debt DESC;
END;
$$ LANGUAGE plpgsql STABLE;

-- 6. Top Products
CREATE OR REPLACE FUNCTION report_top_products(
    p_date_from DATE,
    p_date_to DATE,
    p_limit INT DEFAULT 20
)
RETURNS TABLE (
    product_id BIGINT,
    product_name TEXT,
    sku VARCHAR,
    qty_sold BIGINT,
    revenue NUMERIC,
    transaction_count BIGINT
) AS $$
BEGIN
    RETURN QUERY
    SELECT
        ti.product_id,
        ti.product_name::TEXT,
        ti.sku::VARCHAR,
        SUM(ti.qty)::BIGINT,
        SUM(ti.subtotal),
        COUNT(DISTINCT ti.transaction_id)::BIGINT
    FROM transaction_items ti
    JOIN transactions t ON t.id = ti.transaction_id
    WHERE t.status = 'completed'
      AND t.created_at::date BETWEEN p_date_from AND p_date_to
      AND ti.product_id IS NOT NULL
    GROUP BY ti.product_id, ti.product_name, ti.sku
    ORDER BY SUM(ti.subtotal) DESC
    LIMIT p_limit;
END;
$$ LANGUAGE plpgsql STABLE;
