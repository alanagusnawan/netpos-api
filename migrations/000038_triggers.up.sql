-- ============================================================
-- 1. Auto-journal PENJUALAN (SANGAT KRITIS)
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_transaction()
RETURNS TRIGGER AS $$
DECLARE
    v_hpp NUMERIC := 0;
    v_lines JSONB;
    v_kas NUMERIC;
    v_piutang NUMERIC := 0;
BEGIN
    -- Hanya saat status berubah ke 'completed'
    IF NEW.status = 'completed' AND OLD.status != 'completed' THEN
        -- Hitung HPP total
        SELECT COALESCE(SUM(qty * unit_cost), 0) INTO v_hpp
        FROM transaction_items
        WHERE transaction_id = NEW.id;

        v_kas := NEW.paid_amount;
        IF NEW.payment_type = 'tempo' THEN
            v_piutang := NEW.total - NEW.paid_amount;
        END IF;

        -- Baris dasar: Dr Kas, Cr Pendapatan
        v_lines := jsonb_build_array(
            jsonb_build_object(
                'account_code','1000','debit',v_kas,'credit',0,
                'description','Kas masuk'
            ),
            jsonb_build_object(
                'account_code','4000','debit',0,'credit',NEW.total,
                'description','Penjualan ' || NEW.invoice_no
            )
        );

        -- Dr Piutang jika tempo
        IF v_piutang > 0 THEN
            v_lines := v_lines || jsonb_build_array(
                jsonb_build_object(
                    'account_code','1100','debit',v_piutang,'credit',0,
                    'description','Piutang tempo'
                )
            );
        END IF;

        -- Dr HPP, Cr Persediaan
        IF v_hpp > 0 THEN
            v_lines := v_lines || jsonb_build_array(
                jsonb_build_object(
                    'account_code','5000','debit',v_hpp,'credit',0,
                    'description','HPP'
                ),
                jsonb_build_object(
                    'account_code','1200','debit',0,'credit',v_hpp,
                    'description','Persediaan keluar'
                )
            );
        END IF;

        PERFORM post_journal(
            NEW.created_at::date,
            'Penjualan ' || NEW.invoice_no,
            'transaction',
            NEW.id,
            v_lines,
            NEW.cashier_id
        );
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_transaction
    AFTER UPDATE ON transactions
    FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION auto_journal_transaction();

-- ============================================================
-- 2. Auto-journal EXPENSE
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_expense()
RETURNS TRIGGER AS $$
DECLARE
    v_expense_account VARCHAR;
BEGIN
    -- Hanya jika status posted (INSERT atau UPDATE dari draft)
    IF NEW.status = 'posted' AND (TG_OP = 'INSERT' OR OLD.status = 'draft') THEN
        -- Cari akun beban dari kategori
        SELECT coa.account_code INTO v_expense_account
        FROM chart_of_accounts coa
        WHERE coa.id = (
            SELECT account_id FROM expense_categories
            WHERE id = NEW.category_id
        );

        PERFORM post_journal(
            NEW.expense_date,
            'Beban: ' || NEW.expense_no,
            'expense',
            NEW.id,
            jsonb_build_array(
                jsonb_build_object(
                    'account_code', COALESCE(v_expense_account,'6900'),
                    'debit', NEW.amount, 'credit', 0
                ),
                jsonb_build_object(
                    'account_code','1000','debit',0,'credit',NEW.amount
                )
            ),
            NEW.created_by
        );
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_expense
    AFTER INSERT OR UPDATE ON expenses
    FOR EACH ROW EXECUTE FUNCTION auto_journal_expense();

-- ============================================================
-- 3. Auto-journal CUSTOMER PAYMENT
-- ============================================================
CREATE OR REPLACE FUNCTION auto_journal_customer_payment()
RETURNS TRIGGER AS $$
BEGIN
    PERFORM post_journal(
        NEW.paid_at::date,
        'Pembayaran customer: ' || NEW.payment_no,
        'customer_payment',
        NEW.id,
        jsonb_build_array(
            jsonb_build_object(
                'account_code','1000','debit',NEW.amount,'credit',0,
                'description','Kas masuk'
            ),
            jsonb_build_object(
                'account_code','1100','debit',0,'credit',NEW.amount,
                'description','Piutang lunas'
            )
        ),
        NEW.received_by
    );
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_auto_journal_cust_pay
    AFTER INSERT ON customer_payments
    FOR EACH ROW EXECUTE FUNCTION auto_journal_customer_payment();

-- ============================================================
-- 4. Update customer stats (debt recalc — bukan increment)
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

CREATE TRIGGER trg_update_customer_stats
    AFTER INSERT OR UPDATE ON transactions
    FOR EACH ROW
    WHEN (NEW.customer_id IS NOT NULL)
    EXECUTE FUNCTION trg_recalc_debt();

-- ============================================================
-- 5. Update shift summary (total_sales + total_transactions)
-- ============================================================
CREATE OR REPLACE FUNCTION update_shift_summary()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.status = 'completed' AND OLD.status != 'completed' AND NEW.shift_id IS NOT NULL THEN
        UPDATE shifts
        SET total_sales = total_sales + NEW.total,
            total_transactions = total_transactions + 1
        WHERE id = NEW.shift_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_update_shift_summary
    AFTER UPDATE ON transactions
    FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION update_shift_summary();
