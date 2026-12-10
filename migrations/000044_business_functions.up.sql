-- ============================================================
-- AUTO-JOURNAL: PO RECEIVE
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_po_receive()
RETURNS TRIGGER AS $$
DECLARE
    v_total NUMERIC;
    v_warehouse_id BIGINT;
BEGIN
    SELECT COALESCE(SUM(qty * unit_cost), 0) INTO v_total
    FROM goods_receipt_items WHERE receipt_id = NEW.id;

    IF v_total <= 0 THEN RETURN NEW; END IF;

    SELECT po.warehouse_id INTO v_warehouse_id
    FROM purchase_orders po WHERE po.id = NEW.po_id;

    PERFORM post_journal(
        NEW.received_at::date,
        'Penerimaan barang ' || NEW.receipt_no,
        'goods_receipt', NEW.id,
        jsonb_build_array(
            jsonb_build_object('account_code','1200','debit',v_total,'credit',0,'description','Persediaan masuk'),
            jsonb_build_object('account_code','2000','debit',0,'credit',v_total,'description','Utang supplier')
        ),
        NEW.received_by
    );
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_po_receive
    AFTER INSERT ON goods_receipts
    FOR EACH ROW EXECUTE FUNCTION auto_journal_po_receive();

-- ============================================================
-- AUTO-JOURNAL: SUPPLIER PAYMENT
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_supplier_payment()
RETURNS TRIGGER AS $$
BEGIN
    PERFORM post_journal(
        NEW.paid_at::date,
        'Pembayaran supplier: ' || NEW.payment_no,
        'supplier_payment', NEW.id,
        jsonb_build_array(
            jsonb_build_object('account_code','2000','debit',NEW.amount,'credit',0,'description','Utang lunas'),
            jsonb_build_object('account_code','1000','debit',0,'credit',NEW.amount,'description','Kas keluar')
        ),
        NEW.paid_by
    );
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_sup_pay
    AFTER INSERT ON supplier_payments
    FOR EACH ROW EXECUTE FUNCTION auto_journal_supplier_payment();

-- ============================================================
-- AUTO-JOURNAL: CUSTOMER RETURN
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_customer_return()
RETURNS TRIGGER AS $$
DECLARE
    v_cogs NUMERIC := 0;
    v_lines JSONB;
BEGIN
    IF NEW.source = 'customer' AND NEW.type = 'refund' AND NEW.total_refund > 0 THEN
        SELECT COALESCE(SUM(ri.qty * ti.unit_cost), 0) INTO v_cogs
        FROM return_items ri
        JOIN transaction_items ti ON ti.id = ri.transaction_item_id
        WHERE ri.return_id = NEW.id AND ri.restock = TRUE;

        v_lines := jsonb_build_array(
            jsonb_build_object('account_code','4000','debit',NEW.total_refund,'credit',0,'description','Retur penjualan'),
            jsonb_build_object('account_code','1000','debit',0,'credit',NEW.total_refund,'description','Kas keluar')
        );

        IF v_cogs > 0 THEN
            v_lines := v_lines || jsonb_build_array(
                jsonb_build_object('account_code','1200','debit',v_cogs,'credit',0,'description','Persediaan kembali'),
                jsonb_build_object('account_code','5000','debit',0,'credit',v_cogs,'description','HPP dibalik')
            );
        END IF;

        PERFORM post_journal(
            NEW.created_at::date, 'Retur customer: ' || NEW.return_no,
            'return', NEW.id, v_lines, NEW.processed_by
        );
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_cust_return
    AFTER INSERT ON returns
    FOR EACH ROW EXECUTE FUNCTION auto_journal_customer_return();

-- ============================================================
-- AUTO-JOURNAL: STOCK OPNAME
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_opname_complete()
RETURNS TRIGGER AS $$
DECLARE
    v_loss NUMERIC := 0;
    v_gain NUMERIC := 0;
BEGIN
    IF NEW.status = 'completed' AND OLD.status != 'completed' THEN
        SELECT COALESCE(SUM(difference_value) FILTER (WHERE difference_value < 0), 0) INTO v_loss
        FROM stock_opname_items WHERE opname_id = NEW.id;

        SELECT COALESCE(SUM(difference_value) FILTER (WHERE difference_value > 0), 0) INTO v_gain
        FROM stock_opname_items WHERE opname_id = NEW.id;

        IF v_loss < 0 THEN
            PERFORM post_journal(
                COALESCE(NEW.completed_at, NOW())::date,
                'Selisih kurang opname ' || NEW.opname_no,
                'stock_opname', NEW.id,
                jsonb_build_array(
                    jsonb_build_object('account_code','6900','debit',ABS(v_loss),'credit',0,'description','Beban susut'),
                    jsonb_build_object('account_code','1200','debit',0,'credit',ABS(v_loss),'description','Persediaan hilang')
                ),
                COALESCE(NEW.approved_by, NEW.created_by)
            );
        END IF;

        IF v_gain > 0 THEN
            PERFORM post_journal(
                COALESCE(NEW.completed_at, NOW())::date,
                'Selisih lebih opname ' || NEW.opname_no,
                'stock_opname', NEW.id,
                jsonb_build_array(
                    jsonb_build_object('account_code','1200','debit',v_gain,'credit',0,'description','Persediaan lebih'),
                    jsonb_build_object('account_code','4100','debit',0,'credit',v_gain,'description','Pendapatan lain')
                ),
                COALESCE(NEW.approved_by, NEW.created_by)
            );
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_opname
    AFTER UPDATE ON stock_opnames
    FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION auto_journal_opname_complete();

-- ============================================================
-- AUTO-JOURNAL: REPACKING WASTE
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_repacking()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.status = 'posted' AND NEW.waste_qty > 0 AND NEW.cost_per_unit > 0 THEN
        PERFORM post_journal(
            NEW.repack_date,
            'Susut repacking ' || NEW.repack_no,
            'repacking', NEW.id,
            jsonb_build_array(
                jsonb_build_object('account_code','6900','debit',NEW.waste_qty * NEW.cost_per_unit,'credit',0),
                jsonb_build_object('account_code','1200','debit',0,'credit',NEW.waste_qty * NEW.cost_per_unit)
            ),
            NEW.created_by
        );
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_repacking
    AFTER INSERT ON repacking_logs
    FOR EACH ROW EXECUTE FUNCTION auto_journal_repacking();

-- ============================================================
-- AUTO-JOURNAL: DEPRECIATION
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_depreciation()
RETURNS TRIGGER AS $$
DECLARE
    v_asset fixed_assets%ROWTYPE;
    v_expense_code VARCHAR;
    v_accum_code VARCHAR;
BEGIN
    SELECT * INTO v_asset FROM fixed_assets WHERE id = NEW.asset_id;

    SELECT account_code INTO v_expense_code FROM chart_of_accounts
    WHERE id = v_asset.depreciation_expense_account_id;

    SELECT account_code INTO v_accum_code FROM chart_of_accounts
    WHERE id = v_asset.accumulated_depreciation_account_id;

    IF v_expense_code IS NULL OR v_accum_code IS NULL THEN
        RETURN NEW;
    END IF;

    PERFORM post_journal(
        MAKE_DATE(NEW.period_year, NEW.period_month, 1),
        'Penyusutan ' || v_asset.name || ' ' || NEW.period_month || '/' || NEW.period_year,
        'asset_depreciation', NEW.id,
        jsonb_build_array(
            jsonb_build_object('account_code',v_expense_code,'debit',NEW.depreciation_amount,'credit',0),
            jsonb_build_object('account_code',v_accum_code,'debit',0,'credit',NEW.depreciation_amount)
        ),
        NULL
    );

    UPDATE asset_depreciations SET is_posted = TRUE WHERE id = NEW.id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_depreciation
    AFTER INSERT ON asset_depreciations
    FOR EACH ROW
    WHEN (NEW.is_posted = FALSE)
    EXECUTE FUNCTION auto_journal_depreciation();

-- ============================================================
-- TRANSFER STOCK MOVEMENT LOG
-- ============================================================
CREATE OR REPLACE FUNCTION log_transfer_stock_movement()
RETURNS TRIGGER AS $$
DECLARE r RECORD;
BEGIN
    IF NEW.status = 'in_transit' AND OLD.status = 'draft' THEN
        FOR r IN SELECT * FROM stock_transfer_items WHERE transfer_id = NEW.id LOOP
            INSERT INTO stock_movements (
                product_id, variant_id, warehouse_id, type, qty,
                stock_before, stock_after, reference_type, reference_id, created_by
            )
            SELECT
                r.product_id, r.variant_id, NEW.from_warehouse_id, 'transfer_out', -r.qty_sent,
                i.stock + r.qty_sent, i.stock, 'stock_transfer', NEW.id, NEW.sent_by
            FROM inventory i
            WHERE i.product_id = r.product_id
              AND i.warehouse_id = NEW.from_warehouse_id
              AND (i.variant_id = r.variant_id OR (r.variant_id IS NULL AND i.variant_id IS NULL));
        END LOOP;
    ELSIF NEW.status = 'received' AND OLD.status = 'in_transit' THEN
        FOR r IN SELECT * FROM stock_transfer_items WHERE transfer_id = NEW.id LOOP
            INSERT INTO stock_movements (
                product_id, variant_id, warehouse_id, type, qty,
                stock_before, stock_after, reference_type, reference_id, created_by
            )
            SELECT
                r.product_id, r.variant_id, NEW.to_warehouse_id, 'transfer_in', r.qty_received,
                i.stock - r.qty_received, i.stock, 'stock_transfer', NEW.id, NEW.received_by
            FROM inventory i
            WHERE i.product_id = r.product_id
              AND i.warehouse_id = NEW.to_warehouse_id
              AND (i.variant_id = r.variant_id OR (r.variant_id IS NULL AND i.variant_id IS NULL));
        END LOOP;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_transfer_stock_movement
    AFTER UPDATE ON stock_transfers
    FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION log_transfer_stock_movement();

-- ============================================================
-- AUTO-JOURNAL: SHIFT CLOSE CASH DIFF
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_shift_close()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.status = 'closed' AND OLD.status = 'open' AND COALESCE(NEW.difference, 0) != 0 THEN
        IF NEW.difference > 0 THEN
            PERFORM post_journal(
                CURRENT_DATE, 'Lebih kas shift #' || NEW.id, 'shift_close', NEW.id,
                jsonb_build_array(
                    jsonb_build_object('account_code','1000','debit',NEW.difference,'credit',0),
                    jsonb_build_object('account_code','4100','debit',0,'credit',NEW.difference)
                ),
                NEW.cashier_id
            );
        ELSE
            PERFORM post_journal(
                CURRENT_DATE, 'Kurang kas shift #' || NEW.id, 'shift_close', NEW.id,
                jsonb_build_array(
                    jsonb_build_object('account_code','6900','debit',ABS(NEW.difference),'credit',0),
                    jsonb_build_object('account_code','1000','debit',0,'credit',ABS(NEW.difference))
                ),
                NEW.cashier_id
            );
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_shift_close
    AFTER UPDATE ON shifts
    FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION auto_journal_shift_close();

-- ============================================================
-- MARK EXPIRED BATCHES
-- ============================================================
CREATE OR REPLACE FUNCTION mark_expired_batches()
RETURNS INT AS $$
DECLARE v_count INT;
BEGIN
    UPDATE product_batches
    SET status = 'expired'
    WHERE status = 'active'
      AND expired_date < CURRENT_DATE
      AND qty_remaining > 0;
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN v_count;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- ADD TO CART (atomic reserve)
-- ============================================================
CREATE OR REPLACE FUNCTION add_to_cart(
    p_session_id UUID,
    p_cashier_id BIGINT,
    p_warehouse_id BIGINT,
    p_product_id BIGINT,
    p_variant_id BIGINT,
    p_qty INT
) RETURNS BIGINT AS $$
DECLARE
    v_available INT;
    v_reservation_id BIGINT;
BEGIN
    IF p_qty <= 0 THEN
        RAISE EXCEPTION 'Qty harus lebih dari 0';
    END IF;

    SELECT (stock - reserved) INTO v_available
    FROM inventory
    WHERE product_id = p_product_id
      AND warehouse_id = p_warehouse_id
      AND (variant_id = p_variant_id OR (p_variant_id IS NULL AND variant_id IS NULL))
    FOR UPDATE;

    IF v_available IS NULL OR v_available < p_qty THEN
        RAISE EXCEPTION 'Stok tidak cukup. Tersedia: %, diminta: %', COALESCE(v_available, 0), p_qty;
    END IF;

    UPDATE inventory
    SET reserved = reserved + p_qty, updated_at = NOW()
    WHERE product_id = p_product_id
      AND warehouse_id = p_warehouse_id
      AND (variant_id = p_variant_id OR (p_variant_id IS NULL AND variant_id IS NULL));

    INSERT INTO cart_reservations (
        session_id, cashier_id, warehouse_id, product_id, variant_id, qty
    ) VALUES (
        p_session_id, p_cashier_id, p_warehouse_id, p_product_id, p_variant_id, p_qty
    ) RETURNING id INTO v_reservation_id;

    RETURN v_reservation_id;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- COMPUTE AVG COST (moving average)
-- ============================================================
CREATE OR REPLACE FUNCTION compute_avg_cost(
    p_product_id BIGINT,
    p_warehouse_id BIGINT,
    p_variant_id BIGINT DEFAULT NULL
) RETURNS NUMERIC AS $$
DECLARE
    v_total_value NUMERIC;
    v_total_qty INT;
BEGIN
    SELECT SUM(b.qty_remaining * b.cost), SUM(b.qty_remaining)
    INTO v_total_value, v_total_qty
    FROM product_batches b
    WHERE b.product_id = p_product_id
      AND b.warehouse_id = p_warehouse_id
      AND (b.variant_id = p_variant_id OR (p_variant_id IS NULL AND b.variant_id IS NULL))
      AND b.status = 'active'
      AND b.qty_remaining > 0;

    IF v_total_qty IS NULL OR v_total_qty = 0 THEN
        RETURN 0;
    END IF;

    RETURN ROUND(v_total_value / v_total_qty, 2);
END;
$$ LANGUAGE plpgsql STABLE;

-- ============================================================
-- PROCESS GOODS RECEIPT (atomic)
-- ============================================================
CREATE OR REPLACE FUNCTION process_goods_receipt(p_receipt_id BIGINT)
RETURNS void AS $$
DECLARE
    r RECORD;
    v_warehouse_id BIGINT;
BEGIN
    SELECT po.warehouse_id INTO v_warehouse_id
    FROM goods_receipts gr
    JOIN purchase_orders po ON po.id = gr.po_id
    WHERE gr.id = p_receipt_id;

    IF v_warehouse_id IS NULL THEN
        RAISE EXCEPTION 'Goods receipt % tidak punya PO / warehouse', p_receipt_id;
    END IF;

    FOR r IN SELECT * FROM goods_receipt_items WHERE receipt_id = p_receipt_id LOOP
        -- Batch baru
        INSERT INTO product_batches (
            product_id, variant_id, warehouse_id, batch_no,
            qty_in, qty_remaining, expired_date, cost, supplier_id, po_item_id
        )
        SELECT
            r.product_id, r.variant_id, v_warehouse_id,
            COALESCE(r.batch_no, 'BATCH-' || r.id),
            r.qty, r.qty, r.expired_date, r.unit_cost, gr.supplier_id, r.po_item_id
        FROM goods_receipts gr WHERE gr.id = p_receipt_id;

        -- Inventory upsert
        INSERT INTO inventory (product_id, variant_id, warehouse_id, stock, avg_cost)
        VALUES (r.product_id, r.variant_id, v_warehouse_id, r.qty, r.unit_cost)
        ON CONFLICT (product_id, variant_id, warehouse_id)
        DO UPDATE SET
            stock = inventory.stock + EXCLUDED.stock,
            avg_cost = EXCLUDED.avg_cost,
            updated_at = NOW();

        -- Update PO item
        IF r.po_item_id IS NOT NULL THEN
            UPDATE purchase_order_items
            SET qty_received = qty_received + r.qty
            WHERE id = r.po_item_id;
        END IF;
    END LOOP;

    -- Update PO status jika sudah lengkap
    UPDATE purchase_orders po
    SET status = 'received', updated_at = NOW()
    FROM goods_receipts gr
    WHERE gr.id = p_receipt_id
      AND po.id = gr.po_id
      AND NOT EXISTS (
          SELECT 1 FROM purchase_order_items
          WHERE po_id = po.id AND qty_received < qty_ordered
      );
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- EXECUTE STOCK ADJUSTMENT
-- ============================================================
CREATE OR REPLACE FUNCTION execute_stock_adjustment(
    p_request_id BIGINT,
    p_approved_by BIGINT
) RETURNS void AS $$
DECLARE
    r stock_adjustment_requests%ROWTYPE;
    v_stock_before INT;
BEGIN
    SELECT * INTO r FROM stock_adjustment_requests
    WHERE id = p_request_id FOR UPDATE;

    IF r.status != 'pending' THEN
        RAISE EXCEPTION 'Request % bukan pending', p_request_id;
    END IF;

    SELECT stock INTO v_stock_before FROM inventory
    WHERE product_id = r.product_id
      AND warehouse_id = r.warehouse_id
      AND (variant_id = r.variant_id OR (r.variant_id IS NULL AND variant_id IS NULL))
    FOR UPDATE;

    UPDATE inventory
    SET stock = r.requested_qty, updated_at = NOW()
    WHERE product_id = r.product_id
      AND warehouse_id = r.warehouse_id
      AND (variant_id = r.variant_id OR (r.variant_id IS NULL AND variant_id IS NULL));

    INSERT INTO stock_movements (
        product_id, variant_id, warehouse_id, type, qty,
        stock_before, stock_after, reference_type, reference_id, reason_id, created_by
    ) VALUES (
        r.product_id, r.variant_id, r.warehouse_id, 'adjustment', r.difference,
        v_stock_before, r.requested_qty, 'stock_adjustment', r.id, r.reason_id, p_approved_by
    );

    UPDATE stock_adjustment_requests
    SET status = 'executed',
        approved_by = p_approved_by,
        approved_at = NOW(),
        executed_at = NOW()
    WHERE id = p_request_id;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- SNAPSHOT DAILY STOCK
-- ============================================================
CREATE OR REPLACE FUNCTION snapshot_daily_stock(p_date DATE DEFAULT CURRENT_DATE)
RETURNS INT AS $$
DECLARE v_count INT;
BEGIN
    INSERT INTO daily_stock_snapshots (
        snapshot_date, product_id, variant_id, warehouse_id, qty, qty_value
    )
    SELECT
        p_date, i.product_id, i.variant_id, i.warehouse_id,
        i.stock, i.stock * i.avg_cost
    FROM inventory i
    ON CONFLICT (snapshot_date, product_id, variant_id, warehouse_id)
    DO NOTHING;

    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN v_count;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- EXPIRE OLD CART RESERVATIONS
-- ============================================================
CREATE OR REPLACE FUNCTION expire_old_cart_reservations()
RETURNS INT AS $$
DECLARE
    v_count INT := 0;
    r RECORD;
BEGIN
    FOR r IN
        SELECT * FROM cart_reservations
        WHERE status = 'active' AND expires_at < NOW()
        FOR UPDATE SKIP LOCKED
    LOOP
        UPDATE inventory
        SET reserved = GREATEST(reserved - r.qty, 0), updated_at = NOW()
        WHERE product_id = r.product_id
          AND warehouse_id = r.warehouse_id
          AND (variant_id = r.variant_id OR (r.variant_id IS NULL AND variant_id IS NULL));

        UPDATE cart_reservations
        SET status = 'released',
            released_at = NOW(),
            released_reason = 'expired'
        WHERE id = r.id;

        v_count := v_count + 1;
    END LOOP;
    RETURN v_count;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- CLEANUP OLD LOGS (retention)
-- ============================================================
CREATE OR REPLACE FUNCTION cleanup_old_logs()
RETURNS TABLE(table_name TEXT, deleted_count INT) AS $$
DECLARE v_count INT;
BEGIN
    DELETE FROM login_attempts WHERE created_at < NOW() - INTERVAL '90 days';
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN QUERY SELECT 'login_attempts'::TEXT, v_count;

    DELETE FROM error_logs
    WHERE created_at < NOW() - INTERVAL '30 days'
      AND level NOT IN ('error','fatal');
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN QUERY SELECT 'error_logs'::TEXT, v_count;

    DELETE FROM health_checks WHERE checked_at < NOW() - INTERVAL '7 days';
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN QUERY SELECT 'health_checks'::TEXT, v_count;

    DELETE FROM user_recent_searches WHERE searched_at < NOW() - INTERVAL '30 days';
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN QUERY SELECT 'user_recent_searches'::TEXT, v_count;

    DELETE FROM notifications
    WHERE is_read = TRUE AND created_at < NOW() - INTERVAL '60 days';
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN QUERY SELECT 'notifications'::TEXT, v_count;

    DELETE FROM webhook_logs
    WHERE status IN ('sent','abandoned')
      AND created_at < NOW() - INTERVAL '30 days';
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN QUERY SELECT 'webhook_logs'::TEXT, v_count;

    DELETE FROM job_queue
    WHERE status IN ('completed','failed','cancelled')
      AND created_at < NOW() - INTERVAL '30 days';
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN QUERY SELECT 'job_queue'::TEXT, v_count;

    DELETE FROM wa_link_logs WHERE generated_at < NOW() - INTERVAL '180 days';
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN QUERY SELECT 'wa_link_logs'::TEXT, v_count;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- GENERATE DAILY CLOSING
-- ============================================================
CREATE OR REPLACE FUNCTION generate_daily_closing(
    p_store_id BIGINT,
    p_date DATE,
    p_user_id BIGINT
) RETURNS BIGINT AS $$
DECLARE v_closing_id BIGINT;
BEGIN
    INSERT INTO daily_closings (
        closing_no, store_id, closing_date,
        total_transactions, total_gross_sales, total_discount, total_tax,
        total_net_sales, total_cash, total_qris, total_debit, total_credit,
        total_ewallet, total_tempo, total_completed, total_cancelled, closed_by
    )
    SELECT
        next_sequence('daily_closing'), p_store_id, p_date,
        COUNT(DISTINCT t.id),
        COALESCE(SUM(t.total), 0),
        COALESCE(SUM(t.item_discount + t.order_discount), 0),
        COALESCE(SUM(t.tax_total), 0),
        COALESCE(SUM(t.total), 0) - COALESCE(SUM(t.tax_total), 0),
        COALESCE(SUM(CASE WHEN p.method = 'cash' THEN p.amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN p.method = 'qris' THEN p.amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN p.method = 'debit' THEN p.amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN p.method = 'credit' THEN p.amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN p.method = 'ewallet' THEN p.amount ELSE 0 END), 0),
        COALESCE(SUM(CASE WHEN t.payment_type = 'tempo' THEN t.total - t.paid_amount ELSE 0 END), 0),
        COUNT(DISTINCT t.id) FILTER (WHERE t.status = 'completed'),
        COUNT(DISTINCT t.id) FILTER (WHERE t.status = 'cancelled'),
        p_user_id
    FROM transactions t
    LEFT JOIN payments p ON p.transaction_id = t.id
    WHERE t.store_id = p_store_id
      AND DATE(t.created_at) = p_date
    RETURNING id INTO v_closing_id;

    RETURN v_closing_id;
END;
$$ LANGUAGE plpgsql;
