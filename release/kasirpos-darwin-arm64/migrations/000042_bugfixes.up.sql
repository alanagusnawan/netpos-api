-- ============================================================
-- FIX 1: sync_product_stock juga sync reserved_stock
-- ============================================================
CREATE OR REPLACE FUNCTION sync_product_stock()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        UPDATE products
        SET stock = (SELECT COALESCE(SUM(stock),0) FROM inventory WHERE product_id = OLD.product_id),
            reserved_stock = (SELECT COALESCE(SUM(reserved),0) FROM inventory WHERE product_id = OLD.product_id)
        WHERE id = OLD.product_id;
        RETURN OLD;
    ELSE
        UPDATE products
        SET stock = (SELECT COALESCE(SUM(stock),0) FROM inventory WHERE product_id = NEW.product_id),
            reserved_stock = (SELECT COALESCE(SUM(reserved),0) FROM inventory WHERE product_id = NEW.product_id)
        WHERE id = NEW.product_id;
        RETURN NEW;
    END IF;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- FIX 2: daily_closings unique constraint dengan NULL warehouse
-- ============================================================
ALTER TABLE daily_closings
    DROP CONSTRAINT IF EXISTS daily_closings_store_id_warehouse_id_closing_date_key;
DROP INDEX IF EXISTS uq_daily_closing;
CREATE UNIQUE INDEX uq_daily_closing
    ON daily_closings(store_id, COALESCE(warehouse_id, 0), closing_date);

-- ============================================================
-- FIX 3: FK product_batches.po_item_id & supplier_id
-- ============================================================
ALTER TABLE product_batches
    ADD CONSTRAINT fk_batches_po_item
    FOREIGN KEY (po_item_id) REFERENCES purchase_order_items(id)
    ON DELETE SET NULL;

ALTER TABLE product_batches
    ADD CONSTRAINT fk_batches_supplier
    FOREIGN KEY (supplier_id) REFERENCES suppliers(id)
    ON DELETE SET NULL;

-- ============================================================
-- FIX 4: shifts.warehouse_id NOT NULL
-- ============================================================
UPDATE shifts
SET warehouse_id = (SELECT id FROM warehouses WHERE is_default = TRUE LIMIT 1)
WHERE warehouse_id IS NULL;

ALTER TABLE shifts
    ALTER COLUMN warehouse_id SET NOT NULL;

-- ============================================================
-- FIX 5: transaction_items.source_warehouse_id NOT NULL
-- ============================================================
UPDATE transaction_items ti
SET source_warehouse_id = t.warehouse_id
FROM transactions t
WHERE t.id = ti.transaction_id
  AND ti.source_warehouse_id IS NULL;

ALTER TABLE transaction_items
    ALTER COLUMN source_warehouse_id SET NOT NULL;

-- ============================================================
-- FIX 6: hapus kolom tax_rate duplikat (pakai tax_rate_id)
-- ============================================================
UPDATE products
SET tax_rate_id = (SELECT id FROM tax_rates WHERE is_default = TRUE LIMIT 1)
WHERE tax_rate_id IS NULL AND is_taxable = TRUE;

UPDATE stores
SET default_tax_rate_id = (SELECT id FROM tax_rates WHERE is_default = TRUE LIMIT 1)
WHERE default_tax_rate_id IS NULL;

ALTER TABLE products DROP COLUMN IF EXISTS tax_rate;
ALTER TABLE stores DROP COLUMN IF EXISTS tax_rate;

-- ============================================================
-- FIX 7: transaction_items snapshot lengkap
-- ============================================================
ALTER TABLE transaction_items
    ADD COLUMN IF NOT EXISTS price_list_id BIGINT REFERENCES price_lists(id),
    ADD COLUMN IF NOT EXISTS promotion_id BIGINT REFERENCES promotions(id),
    ADD COLUMN IF NOT EXISTS tax_rate_id BIGINT REFERENCES tax_rates(id),
    ADD COLUMN IF NOT EXISTS tax_rate_snapshot NUMERIC(5,2),
    ADD COLUMN IF NOT EXISTS tax_included BOOLEAN DEFAULT TRUE;

-- ============================================================
-- FIX 8: payments snapshot fee & COA
-- ============================================================
ALTER TABLE payments
    ADD COLUMN IF NOT EXISTS gateway_fee NUMERIC(14,2) DEFAULT 0,
    ADD COLUMN IF NOT EXISTS net_amount NUMERIC(14,2),
    ADD COLUMN IF NOT EXISTS coa_id BIGINT REFERENCES chart_of_accounts(id);

CREATE OR REPLACE FUNCTION set_payment_net_amount()
RETURNS TRIGGER AS $$
BEGIN
    NEW.net_amount := NEW.amount - COALESCE(NEW.gateway_fee, 0);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_set_payment_net
    BEFORE INSERT OR UPDATE ON payments
    FOR EACH ROW EXECUTE FUNCTION set_payment_net_amount();

-- ============================================================
-- FIX 9: customer debt FULL recalc (bukan increment)
-- ============================================================
CREATE OR REPLACE FUNCTION recalc_customer_debt(p_customer_id BIGINT)
RETURNS void AS $$
BEGIN
    UPDATE customers
    SET current_debt = COALESCE((
        SELECT SUM(t.total - t.paid_amount)
        FROM transactions t
        WHERE t.customer_id = p_customer_id
          AND t.payment_type = 'tempo'
          AND t.payment_status != 'paid'
          AND t.status = 'completed'
    ), 0)
    WHERE id = p_customer_id;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION trg_recalc_debt()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.customer_id IS NOT NULL THEN
        PERFORM recalc_customer_debt(NEW.customer_id);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_update_customer_stats ON transactions;
CREATE TRIGGER trg_update_customer_stats
    AFTER INSERT OR UPDATE ON transactions
    FOR EACH ROW
    WHEN (NEW.customer_id IS NOT NULL)
    EXECUTE FUNCTION trg_recalc_debt();

-- ============================================================
-- FIX 10: Index tambahan untuk performa
-- ============================================================
CREATE INDEX IF NOT EXISTS idx_inventory_low_stock
    ON inventory(warehouse_id, product_id)
    WHERE stock <= 0;
CREATE INDEX IF NOT EXISTS idx_transaction_items_batch
    ON transaction_items(batch_id)
    WHERE batch_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_product_batches_qty
    ON product_batches(warehouse_id, product_id, expired_date)
    WHERE status = 'active' AND qty_remaining > 0;
CREATE INDEX IF NOT EXISTS idx_cart_res_cashier_wh
    ON cart_reservations(cashier_id, warehouse_id)
    WHERE status = 'active';
CREATE INDEX IF NOT EXISTS idx_journal_entries_ref_posted
    ON journal_entries(reference_type, reference_id)
    WHERE is_posted = TRUE;
