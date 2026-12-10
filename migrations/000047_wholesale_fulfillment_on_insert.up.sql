-- ============================================================
-- Fulfillment: buat task juga saat transaksi di-insert langsung
-- dengan status completed (checkout POS), bukan hanya saat update.
-- ============================================================
CREATE OR REPLACE FUNCTION create_fulfillment_tasks()
RETURNS TRIGGER AS $$
DECLARE
    v_mode store_mode;
    v_enabled BOOLEAN;
    wh RECORD;
    task_id BIGINT;
    seq INT := 0;
BEGIN
    -- Buat task saat transaksi menjadi completed (insert maupun update)
    IF NEW.status = 'completed'
       AND (TG_OP = 'INSERT' OR OLD.status IS DISTINCT FROM 'completed') THEN
        -- Cek mode toko
        SELECT mode INTO v_mode FROM stores WHERE id = NEW.store_id;
        v_enabled := v_mode IN ('grosir','hybrid');

        IF v_enabled
           AND NOT EXISTS (SELECT 1 FROM fulfillment_tasks WHERE transaction_id = NEW.id) THEN
            -- Buat 1 task per warehouse yang terlibat
            FOR wh IN
                SELECT DISTINCT source_warehouse_id
                FROM transaction_items
                WHERE transaction_id = NEW.id
                  AND source_warehouse_id IS NOT NULL
            LOOP
                seq := seq + 1;

                INSERT INTO fulfillment_tasks (
                    task_no, transaction_id, warehouse_id, status
                ) VALUES (
                    next_sequence('fulfillment'),
                    NEW.id,
                    wh.source_warehouse_id,
                    'pending'
                ) RETURNING id INTO task_id;

                -- Insert semua item dari warehouse tersebut
                INSERT INTO fulfillment_items (
                    task_id, transaction_item_id, product_id, variant_id, batch_id,
                    product_name, sku, qty_required, sort_order
                )
                SELECT
                    task_id, ti.id, ti.product_id, ti.variant_id, ti.batch_id,
                    ti.product_name, ti.sku, ti.qty, ti.id
                FROM transaction_items ti
                WHERE ti.transaction_id = NEW.id
                  AND ti.source_warehouse_id = wh.source_warehouse_id;

                -- Log
                INSERT INTO fulfillment_activity_logs (task_id, user_id, action, note)
                VALUES (task_id, NEW.cashier_id, 'create', 'Auto-created on transaction completed');
            END LOOP;
        END IF;
    END IF;

    -- Cancel semua task jika transaksi void/refund
    IF TG_OP = 'UPDATE'
       AND NEW.status IN ('cancelled','refunded')
       AND OLD.status NOT IN ('cancelled','refunded') THEN
        UPDATE fulfillment_tasks
        SET status = 'cancelled'
        WHERE transaction_id = NEW.id
          AND status IN ('pending','picking','ready');
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_create_fulfillment ON transactions;
-- Deferred agar item transaksi sudah tersimpan saat trigger dievaluasi (INSERT checkout).
CREATE CONSTRAINT TRIGGER trg_create_fulfillment
    AFTER INSERT OR UPDATE ON transactions
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW
    EXECUTE FUNCTION create_fulfillment_tasks();
