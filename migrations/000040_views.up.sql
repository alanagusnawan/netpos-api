-- ============================================================
-- V_TRIAL_BALANCE — Trial Balance realtime
-- ============================================================
CREATE OR REPLACE VIEW v_trial_balance AS
SELECT
    coa.account_code,
    coa.account_name,
    coa.account_type,
    COALESCE(SUM(jl.debit), 0) AS total_debit,
    COALESCE(SUM(jl.credit), 0) AS total_credit,
    COALESCE(SUM(jl.debit), 0) - COALESCE(SUM(jl.credit), 0) AS balance
FROM chart_of_accounts coa
LEFT JOIN journal_lines jl ON jl.account_id = coa.id
LEFT JOIN journal_entries je ON je.id = jl.entry_id AND je.is_posted = TRUE
WHERE coa.is_header = FALSE
GROUP BY coa.id, coa.account_code, coa.account_name, coa.account_type
ORDER BY coa.account_code;

-- ============================================================
-- V_INCOME_STATEMENT — Laba Rugi
-- ============================================================
CREATE OR REPLACE VIEW v_income_statement AS
SELECT
    coa.account_code,
    coa.account_name,
    coa.account_type,
    COALESCE(SUM(jl.debit), 0) AS total_debit,
    COALESCE(SUM(jl.credit), 0) AS total_credit,
    CASE
        WHEN coa.account_type = 'revenue' THEN
            COALESCE(SUM(jl.credit), 0) - COALESCE(SUM(jl.debit), 0)
        WHEN coa.account_type = 'expense' THEN
            COALESCE(SUM(jl.debit), 0) - COALESCE(SUM(jl.credit), 0)
        ELSE 0
    END AS net_amount
FROM chart_of_accounts coa
LEFT JOIN journal_lines jl ON jl.account_id = coa.id
LEFT JOIN journal_entries je ON je.id = jl.entry_id AND je.is_posted = TRUE
WHERE coa.account_type IN ('revenue', 'expense')
  AND coa.is_header = FALSE
GROUP BY coa.id, coa.account_code, coa.account_name, coa.account_type
ORDER BY coa.account_type, coa.account_code;

-- ============================================================
-- V_BALANCE_SHEET — Neraca
-- ============================================================
CREATE OR REPLACE VIEW v_balance_sheet AS
SELECT
    coa.account_code,
    coa.account_name,
    coa.account_type,
    CASE
        WHEN coa.normal_balance = 'debit' THEN
            COALESCE(SUM(jl.debit), 0) - COALESCE(SUM(jl.credit), 0)
        ELSE
            COALESCE(SUM(jl.credit), 0) - COALESCE(SUM(jl.debit), 0)
    END AS balance
FROM chart_of_accounts coa
LEFT JOIN journal_lines jl ON jl.account_id = coa.id
LEFT JOIN journal_entries je ON je.id = jl.entry_id AND je.is_posted = TRUE
WHERE coa.account_type IN ('asset', 'liability', 'equity')
  AND coa.is_header = FALSE
GROUP BY coa.id, coa.account_code, coa.account_name, coa.account_type, coa.normal_balance
ORDER BY coa.account_type, coa.account_code;

-- ============================================================
-- V_STOCK_BY_WAREHOUSE — Stok per warehouse
-- ============================================================
CREATE OR REPLACE VIEW v_stock_by_warehouse AS
SELECT
    p.id AS product_id,
    p.sku,
    p.name AS product_name,
    w.id AS warehouse_id,
    w.name AS warehouse_name,
    w.type AS warehouse_type,
    COALESCE(i.stock, 0) AS stock,
    COALESCE(i.reserved, 0) AS reserved,
    COALESCE(i.stock, 0) - COALESCE(i.reserved, 0) AS available,
    p.low_stock_threshold,
    CASE
        WHEN COALESCE(i.stock, 0) <= p.low_stock_threshold THEN TRUE
        ELSE FALSE
    END AS is_low
FROM products p
CROSS JOIN warehouses w
LEFT JOIN inventory i ON i.product_id = p.id AND i.warehouse_id = w.id
WHERE p.deleted_at IS NULL
  AND p.track_stock = TRUE
  AND w.is_active = TRUE;

-- ============================================================
-- V_REORDER_SUGGESTIONS — Produk perlu reorder
-- ============================================================
CREATE OR REPLACE VIEW v_reorder_suggestions AS
SELECT
    p.id AS product_id,
    p.name AS product_name,
    p.reorder_point,
    COALESCE(SUM(i.stock), 0) AS total_stock,
    ps.supplier_id,
    s.name AS supplier_name,
    ps.min_order_qty,
    ps.lead_time_days,
    ps.last_cost,
    GREATEST(
        p.reorder_point - COALESCE(SUM(i.stock), 0),
        COALESCE(ps.min_order_qty, 1)
    ) AS suggested_qty
FROM products p
LEFT JOIN inventory i ON i.product_id = p.id
LEFT JOIN product_suppliers ps
    ON ps.product_id = p.id
    AND ps.is_preferred = TRUE
    AND ps.is_active = TRUE
LEFT JOIN suppliers s ON s.id = ps.supplier_id
WHERE p.track_stock = TRUE
  AND p.deleted_at IS NULL
  AND p.reorder_point > 0
GROUP BY
    p.id, p.name, p.reorder_point,
    ps.supplier_id, s.name,
    ps.min_order_qty, ps.lead_time_days, ps.last_cost
HAVING COALESCE(SUM(i.stock), 0) <= p.reorder_point;

-- ============================================================
-- V_ACTIVE_FULFILLMENT_TASKS — Task fulfillment aktif
-- ============================================================
CREATE OR REPLACE VIEW v_active_fulfillment_tasks AS
SELECT
    t.id,
    t.task_no,
    t.transaction_id,
    tx.invoice_no,
    tx.customer_id,
    c.name AS customer_name,
    t.warehouse_id,
    w.name AS warehouse_name,
    t.status,
    t.assigned_to,
    u.name AS assigned_to_name,
    (SELECT COUNT(*) FROM fulfillment_items WHERE task_id = t.id) AS total_items,
    (SELECT COUNT(*) FROM fulfillment_items
     WHERE task_id = t.id AND status = 'pending') AS pending_items,
    (SELECT COUNT(*) FROM fulfillment_items
     WHERE task_id = t.id AND status = 'picked') AS picked_items,
    (SELECT COUNT(*) FROM fulfillment_items
     WHERE task_id = t.id AND status = 'missing') AS missing_items,
    t.created_at,
    t.claimed_at,
    t.ready_at
FROM fulfillment_tasks t
JOIN transactions tx ON tx.id = t.transaction_id
JOIN warehouses w ON w.id = t.warehouse_id
LEFT JOIN customers c ON c.id = tx.customer_id
LEFT JOIN users u ON u.id = t.assigned_to
WHERE t.status IN ('pending', 'picking', 'ready');

-- ============================================================
-- V_BATCHES_EXPIRING_SOON — Batch expiring ≤30 hari
-- ============================================================
CREATE OR REPLACE VIEW v_batches_expiring_soon AS
SELECT
    b.id AS batch_id,
    p.id AS product_id,
    p.name AS product_name,
    b.warehouse_id,
    b.batch_no,
    b.qty_remaining,
    b.expired_date,
    (b.expired_date - CURRENT_DATE) AS days_to_expiry
FROM product_batches b
JOIN products p ON p.id = b.product_id
WHERE b.status = 'active'
  AND b.qty_remaining > 0
  AND b.expired_date IS NOT NULL
  AND b.expired_date <= CURRENT_DATE + INTERVAL '30 days'
ORDER BY b.expired_date ASC;

-- ============================================================
-- MV_DAILY_SALES — Materialized view laporan harian
-- Refresh tiap 5-15 menit via cron Go
-- ============================================================
CREATE MATERIALIZED VIEW mv_daily_sales AS
SELECT
    DATE(created_at) AS sale_date,
    store_id,
    COUNT(*) AS total_transactions,
    SUM(total) AS total_revenue,
    SUM(tax_total) AS total_tax,
    SUM(item_discount + order_discount) AS total_discount,
    COUNT(DISTINCT customer_id) FILTER (WHERE customer_id IS NOT NULL) AS unique_members
FROM transactions
WHERE status = 'completed'
GROUP BY DATE(created_at), store_id;

CREATE UNIQUE INDEX idx_mv_daily_sales
    ON mv_daily_sales(sale_date, store_id);
