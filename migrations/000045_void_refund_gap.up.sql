-- ============================================================
-- VOID TRANSACTION → JOURNAL REVERSAL
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_void_transaction()
RETURNS TRIGGER AS $$
DECLARE
    v_original_entry journal_entries%ROWTYPE;
    v_lines JSONB := '[]'::jsonb;
    v_line RECORD;
BEGIN
    IF NEW.status IN ('cancelled','refunded') AND OLD.status = 'completed' THEN
        SELECT * INTO v_original_entry FROM journal_entries
        WHERE reference_type = 'transaction'
          AND reference_id = NEW.id
        ORDER BY id DESC LIMIT 1;

        IF v_original_entry.id IS NOT NULL THEN
            FOR v_line IN
                SELECT coa.account_code, jl.debit, jl.credit
                FROM journal_lines jl
                JOIN chart_of_accounts coa ON coa.id = jl.account_id
                WHERE jl.entry_id = v_original_entry.id
            LOOP
                v_lines := v_lines || jsonb_build_array(
                    jsonb_build_object(
                        'account_code', v_line.account_code,
                        'debit', v_line.credit,
                        'credit', v_line.debit,
                        'description', 'Reversal ' || NEW.invoice_no
                    )
                );
            END LOOP;

            PERFORM post_journal(
                CURRENT_DATE,
                'Void transaksi ' || NEW.invoice_no,
                'void_transaction', NEW.id,
                v_lines, NEW.cashier_id
            );
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_void
    AFTER UPDATE ON transactions
    FOR EACH ROW
    WHEN (OLD.status = 'completed' AND NEW.status IN ('cancelled','refunded'))
    EXECUTE FUNCTION auto_journal_void_transaction();

-- ============================================================
-- REFUND AFTER PAID → UPDATE TRANSACTION STATUS
-- ============================================================
CREATE OR REPLACE FUNCTION update_transaction_after_return()
RETURNS TRIGGER AS $$
DECLARE
    v_total_return NUMERIC;
    v_total_tx NUMERIC;
BEGIN
    IF NEW.transaction_id IS NULL THEN RETURN NEW; END IF;

    SELECT COALESCE(SUM(total_refund), 0) INTO v_total_return
    FROM returns
    WHERE transaction_id = NEW.transaction_id AND source = 'customer';

    SELECT total INTO v_total_tx FROM transactions WHERE id = NEW.transaction_id;

    IF v_total_return >= v_total_tx THEN
        UPDATE transactions
        SET status = 'refunded', payment_status = 'refunded'
        WHERE id = NEW.transaction_id;
    ELSIF v_total_return > 0 THEN
        UPDATE transactions
        SET payment_status = 'partial'
        WHERE id = NEW.transaction_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_update_tx_after_return
    AFTER INSERT ON returns
    FOR EACH ROW
    WHEN (NEW.source = 'customer')
    EXECUTE FUNCTION update_transaction_after_return();

-- ============================================================
-- GIFT CARD ISSUE → JOURNAL
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_gift_card_issue()
RETURNS TRIGGER AS $$
BEGIN
    PERFORM post_journal(
        CURRENT_DATE,
        'Issue gift card ' || NEW.code,
        'gift_card_issue', NEW.id,
        jsonb_build_array(
            jsonb_build_object('account_code','1000','debit',NEW.initial_balance,'credit',0,'description','Kas masuk'),
            jsonb_build_object('account_code','2000','debit',0,'credit',NEW.initial_balance,'description','Liabilitas gift card')
        ),
        NULL
    );
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_gift_card
    AFTER INSERT ON gift_cards
    FOR EACH ROW
    WHEN (NEW.initial_balance > 0)
    EXECUTE FUNCTION auto_journal_gift_card_issue();

-- ============================================================
-- STORE CREDIT ISSUE → JOURNAL
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_store_credit_issue()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.balance > 0 THEN
        PERFORM post_journal(
            CURRENT_DATE,
            'Store credit ' || NEW.code,
            'store_credit_issue', NEW.id,
            jsonb_build_array(
                jsonb_build_object('account_code','4000','debit',NEW.balance,'credit',0,'description','Retur jadi kredit'),
                jsonb_build_object('account_code','2000','debit',0,'credit',NEW.balance,'description','Liabilitas store credit')
            ),
            NULL
        );
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_store_credit
    AFTER INSERT ON store_credits
    FOR EACH ROW EXECUTE FUNCTION auto_journal_store_credit_issue();

-- ============================================================
-- MARK EXPIRED BATCHES WITH JOURNAL
-- ============================================================
CREATE OR REPLACE FUNCTION mark_expired_batches_with_journal()
RETURNS INT AS $$
DECLARE
    v_count INT := 0;
    r RECORD;
BEGIN
    FOR r IN
        SELECT b.id, b.product_id, b.variant_id, b.warehouse_id,
               b.qty_remaining, b.cost
        FROM product_batches b
        WHERE b.status = 'active'
          AND b.expired_date < CURRENT_DATE
          AND b.qty_remaining > 0
        FOR UPDATE SKIP LOCKED
    LOOP
        UPDATE product_batches SET status = 'expired' WHERE id = r.id;

        UPDATE inventory
        SET stock = GREATEST(stock - r.qty_remaining, 0), updated_at = NOW()
        WHERE product_id = r.product_id
          AND warehouse_id = r.warehouse_id
          AND (variant_id = r.variant_id OR (r.variant_id IS NULL AND variant_id IS NULL));

        INSERT INTO stock_movements (
            product_id, variant_id, warehouse_id, type, qty,
            stock_before, stock_after, unit_cost, reference_type, reference_id
        )
        SELECT
            r.product_id, r.variant_id, r.warehouse_id, 'expired', -r.qty_remaining,
            i.stock + r.qty_remaining, i.stock, r.cost, 'batch_expiry', r.id
        FROM inventory i
        WHERE i.product_id = r.product_id
          AND i.warehouse_id = r.warehouse_id
          AND (i.variant_id = r.variant_id OR (r.variant_id IS NULL AND i.variant_id IS NULL));

        IF r.qty_remaining * r.cost > 0 THEN
            PERFORM post_journal(
                CURRENT_DATE,
                'Barang expired batch #' || r.id,
                'batch_expired', r.id,
                jsonb_build_array(
                    jsonb_build_object('account_code','6900','debit',r.qty_remaining * r.cost,'credit',0,'description','Beban expired'),
                    jsonb_build_object('account_code','1200','debit',0,'credit',r.qty_remaining * r.cost,'description','Persediaan write-off')
                ),
                NULL
            );
        END IF;

        v_count := v_count + 1;
    END LOOP;
    RETURN v_count;
END;
$$ LANGUAGE plpgsql;
