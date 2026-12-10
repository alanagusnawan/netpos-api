-- ============================================================
-- FULFILLMENT TASKS (picking checklist per warehouse)
-- Hanya aktif di mode grosir/hybrid (cek di trigger)
-- ============================================================
CREATE TABLE fulfillment_tasks (
    id BIGSERIAL PRIMARY KEY,
    task_no VARCHAR(50) UNIQUE NOT NULL,
    transaction_id BIGINT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    warehouse_id BIGINT NOT NULL REFERENCES warehouses(id),

    status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending','picking','ready','handed_over','cancelled')),

    assigned_to BIGINT REFERENCES users(id),
    claimed_at TIMESTAMPTZ,
    ready_at TIMESTAMPTZ,
    handed_over_at TIMESTAMPTZ,
    handed_over_by BIGINT REFERENCES users(id),

    note TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_ft_transaction ON fulfillment_tasks(transaction_id);
CREATE INDEX idx_ft_warehouse_status
    ON fulfillment_tasks(warehouse_id, status)
    WHERE status IN ('pending','picking','ready');
CREATE INDEX idx_ft_assigned
    ON fulfillment_tasks(assigned_to)
    WHERE status IN ('pending','picking');

CREATE TRIGGER trg_ft_updated
    BEFORE UPDATE ON fulfillment_tasks
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ============================================================
-- FULFILLMENT ITEMS (checklist per item)
-- ============================================================
CREATE TABLE fulfillment_items (
    id BIGSERIAL PRIMARY KEY,
    task_id BIGINT NOT NULL REFERENCES fulfillment_tasks(id) ON DELETE CASCADE,
    transaction_item_id BIGINT NOT NULL REFERENCES transaction_items(id),

    product_id BIGINT NOT NULL,
    variant_id BIGINT,
    batch_id BIGINT,

    -- Snapshot
    product_name TEXT NOT NULL,
    sku TEXT NOT NULL,
    location_code VARCHAR(50),       -- rak / lorong

    qty_required INT NOT NULL CHECK (qty_required > 0),
    qty_picked INT DEFAULT 0 CHECK (qty_picked >= 0),

    status VARCHAR(20) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending','picked','missing','substituted')),

    picked_by BIGINT REFERENCES users(id),
    picked_at TIMESTAMPTZ,
    note TEXT,
    sort_order INT DEFAULT 0
);

CREATE INDEX idx_fi_task ON fulfillment_items(task_id, sort_order);
CREATE INDEX idx_fi_pending ON fulfillment_items(task_id)
    WHERE status = 'pending';

-- ============================================================
-- FULFILLMENT ACTIVITY LOGS (audit)
-- ============================================================
CREATE TABLE fulfillment_activity_logs (
    id BIGSERIAL PRIMARY KEY,
    task_id BIGINT NOT NULL REFERENCES fulfillment_tasks(id) ON DELETE CASCADE,
    item_id BIGINT REFERENCES fulfillment_items(id),
    user_id BIGINT REFERENCES users(id),
    action VARCHAR(50) NOT NULL,
        -- 'create','claim','release','pick','unpick','mark_missing','ready','handover','cancel'
    note TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_fal_task ON fulfillment_activity_logs(task_id, created_at DESC);

-- ============================================================
-- TRIGGER: auto-create fulfillment tasks saat transaksi completed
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
    -- Hanya jika status berubah ke 'completed'
    IF NEW.status = 'completed' AND OLD.status != 'completed' THEN
        -- Cek mode toko
        SELECT mode INTO v_mode FROM stores WHERE id = NEW.store_id;
        v_enabled := v_mode IN ('grosir','hybrid');

        IF v_enabled THEN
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
    IF NEW.status IN ('cancelled','refunded')
       AND OLD.status NOT IN ('cancelled','refunded') THEN
        UPDATE fulfillment_tasks
        SET status = 'cancelled'
        WHERE transaction_id = NEW.id
          AND status IN ('pending','picking','ready');
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_create_fulfillment
    AFTER UPDATE ON transactions
    FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION create_fulfillment_tasks();

-- ============================================================
-- TRIGGER: auto-ready saat semua item picked
-- ============================================================
CREATE OR REPLACE FUNCTION update_task_ready()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.status != OLD.status THEN
        -- Jika tidak ada item pending lagi, set ready
        IF NOT EXISTS (
            SELECT 1 FROM fulfillment_items
            WHERE task_id = NEW.task_id AND status = 'pending'
        ) THEN
            UPDATE fulfillment_tasks
            SET status = 'ready', ready_at = NOW()
            WHERE id = NEW.task_id
              AND status IN ('pending','picking');
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_task_ready
    AFTER UPDATE ON fulfillment_items
    FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION update_task_ready();
