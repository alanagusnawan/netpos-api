-- ============================================================
-- 1. next_sequence — generator nomor dokumen atomic
-- ============================================================
CREATE OR REPLACE FUNCTION next_sequence(p_code VARCHAR)
RETURNS VARCHAR AS $$
DECLARE
    v_seq RECORD;
    v_result VARCHAR;
    v_today DATE := CURRENT_DATE;
BEGIN
    SELECT * INTO v_seq FROM sequences WHERE code = p_code FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'Sequence % tidak ditemukan', p_code;
    END IF;

    -- Reset berdasarkan period
    IF v_seq.reset_period = 'daily' AND v_seq.last_reset_at < v_today THEN
        v_seq.next_number := 1;
        v_seq.last_reset_at := v_today;
    ELSIF v_seq.reset_period = 'monthly' AND
          DATE_TRUNC('month', v_seq.last_reset_at) < DATE_TRUNC('month', v_today) THEN
        v_seq.next_number := 1;
        v_seq.last_reset_at := v_today;
    ELSIF v_seq.reset_period = 'yearly' AND
          DATE_TRUNC('year', v_seq.last_reset_at) < DATE_TRUNC('year', v_today) THEN
        v_seq.next_number := 1;
        v_seq.last_reset_at := v_today;
    END IF;

    -- Format
    v_result := REPLACE(v_seq.format_pattern, '{prefix}', v_seq.prefix);
    v_result := REPLACE(v_result, '{date}', TO_CHAR(v_today, 'YYYYMMDD'));
    v_result := REPLACE(v_result, '{year}', TO_CHAR(v_today, 'YYYY'));
    v_result := REPLACE(v_result, '{month}', TO_CHAR(v_today, 'MM'));
    v_result := REPLACE(v_result, '{year}{month}', TO_CHAR(v_today, 'YYYYMM'));
    v_result := REPLACE(v_result, '{number:6}', LPAD(v_seq.next_number::text, 6, '0'));
    v_result := REPLACE(v_result, '{number:5}', LPAD(v_seq.next_number::text, 5, '0'));
    v_result := REPLACE(v_result, '{number:4}', LPAD(v_seq.next_number::text, 4, '0'));
    v_result := REPLACE(v_result, '{number:3}', LPAD(v_seq.next_number::text, 3, '0'));
    v_result := REPLACE(v_result, '{number}', v_seq.next_number::text);

    -- Update next_number
    UPDATE sequences
    SET next_number = v_seq.next_number + 1,
        last_reset_at = v_seq.last_reset_at,
        updated_at = NOW()
    WHERE code = p_code;

    RETURN v_result;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- 2. post_journal — insert jurnal balance (dipanggil semua auto-journal)
-- ============================================================
CREATE OR REPLACE FUNCTION post_journal(
    p_entry_date DATE,
    p_description TEXT,
    p_reference_type VARCHAR,
    p_reference_id BIGINT,
    p_lines JSONB,
    p_created_by BIGINT
) RETURNS BIGINT AS $$
DECLARE
    v_entry_id BIGINT;
    v_line JSONB;
    v_total_debit NUMERIC := 0;
    v_total_credit NUMERIC := 0;
    v_account_id BIGINT;
BEGIN
    INSERT INTO journal_entries (
        entry_no, entry_date, description,
        reference_type, reference_id, created_by
    ) VALUES (
        next_sequence('journal'), p_entry_date, p_description,
        p_reference_type, p_reference_id, p_created_by
    ) RETURNING id INTO v_entry_id;

    FOR v_line IN SELECT * FROM jsonb_array_elements(p_lines) LOOP
        -- Cari account_id dari account_code
        SELECT id INTO v_account_id
        FROM chart_of_accounts
        WHERE account_code = v_line->>'account_code';

        IF v_account_id IS NULL THEN
            RAISE EXCEPTION 'Akun % tidak ditemukan', v_line->>'account_code';
        END IF;

        INSERT INTO journal_lines (
            entry_id, account_id, debit, credit, description
        ) VALUES (
            v_entry_id, v_account_id,
            COALESCE((v_line->>'debit')::numeric, 0),
            COALESCE((v_line->>'credit')::numeric, 0),
            v_line->>'description'
        );

        v_total_debit := v_total_debit + COALESCE((v_line->>'debit')::numeric, 0);
        v_total_credit := v_total_credit + COALESCE((v_line->>'credit')::numeric, 0);
    END LOOP;

    IF v_total_debit != v_total_credit THEN
        RAISE EXCEPTION 'Jurnal tidak balance: D=% C=%', v_total_debit, v_total_credit;
    END IF;

    UPDATE journal_entries
    SET total_debit = v_total_debit,
        total_credit = v_total_credit,
        is_posted = TRUE,
        posted_at = NOW()
    WHERE id = v_entry_id;

    RETURN v_entry_id;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- 3. claim_next_job — worker queue atomic
-- ============================================================
CREATE OR REPLACE FUNCTION claim_next_job(p_worker_id VARCHAR)
RETURNS BIGINT AS $$
DECLARE
    v_job_id BIGINT;
BEGIN
    SELECT id INTO v_job_id FROM job_queue
    WHERE status = 'pending' AND scheduled_at <= NOW()
    ORDER BY priority ASC, scheduled_at ASC
    LIMIT 1
    FOR UPDATE SKIP LOCKED;

    IF v_job_id IS NULL THEN RETURN NULL; END IF;

    UPDATE job_queue
    SET status = 'running',
        locked_by = p_worker_id,
        locked_until = NOW() + INTERVAL '5 minutes',
        started_at = NOW(),
        attempts = attempts + 1
    WHERE id = v_job_id;

    RETURN v_job_id;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- 4. is_login_locked — brute force protection
-- ============================================================
CREATE OR REPLACE FUNCTION is_login_locked(
    p_identifier VARCHAR,
    p_window_minutes INT DEFAULT 15,
    p_max_attempts INT DEFAULT 5
) RETURNS BOOLEAN AS $$
    SELECT COUNT(*) >= p_max_attempts
    FROM login_attempts
    WHERE identifier = p_identifier
      AND success = FALSE
      AND created_at > NOW() - (p_window_minutes || ' minutes')::interval;
$$ LANGUAGE sql STABLE;

-- ============================================================
-- 5. release_expired_cart_reservations — cleanup task
-- ============================================================
CREATE OR REPLACE FUNCTION release_expired_cart_reservations()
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
        SET reserved = GREATEST(reserved - r.qty, 0),
            updated_at = NOW()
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
-- 6. close_fiscal_period — tutup buku bulanan
-- ============================================================
CREATE OR REPLACE FUNCTION close_fiscal_period(
    p_period_id BIGINT,
    p_closed_by BIGINT
) RETURNS void AS $$
DECLARE
    v_period fiscal_periods%ROWTYPE;
BEGIN
    SELECT * INTO v_period FROM fiscal_periods
    WHERE id = p_period_id FOR UPDATE;

    IF v_period.status = 'closed' THEN
        RAISE EXCEPTION 'Periode sudah ditutup';
    END IF;

    -- Snapshot saldo akhir periode
    INSERT INTO fiscal_period_balances (
        period_id, account_id,
        opening_debit, opening_credit,
        period_debit, period_credit,
        closing_debit, closing_credit
    )
    SELECT
        p_period_id, coa.id,
        -- Opening = semua jurnal sebelum periode
        COALESCE((
            SELECT SUM(debit) FROM journal_lines jl
            JOIN journal_entries je ON je.id = jl.entry_id
            WHERE je.entry_date < v_period.start_date
              AND je.is_posted = TRUE
              AND jl.account_id = coa.id
        ), 0),
        COALESCE((
            SELECT SUM(credit) FROM journal_lines jl
            JOIN journal_entries je ON je.id = jl.entry_id
            WHERE je.entry_date < v_period.start_date
              AND je.is_posted = TRUE
              AND jl.account_id = coa.id
        ), 0),
        -- Period = jurnal di dalam periode
        COALESCE((
            SELECT SUM(debit) FROM journal_lines jl
            JOIN journal_entries je ON je.id = jl.entry_id
            WHERE je.entry_date BETWEEN v_period.start_date AND v_period.end_date
              AND je.is_posted = TRUE
              AND jl.account_id = coa.id
        ), 0),
        COALESCE((
            SELECT SUM(credit) FROM journal_lines jl
            JOIN journal_entries je ON je.id = jl.entry_id
            WHERE je.entry_date BETWEEN v_period.start_date AND v_period.end_date
              AND je.is_posted = TRUE
              AND jl.account_id = coa.id
        ), 0),
        0, 0
    FROM chart_of_accounts coa
    WHERE coa.is_header = FALSE
    ON CONFLICT (period_id, account_id) DO NOTHING;

    UPDATE fiscal_period_balances
    SET closing_debit = opening_debit + period_debit,
        closing_credit = opening_credit + period_credit
    WHERE period_id = p_period_id;

    UPDATE fiscal_periods
    SET status = 'closed',
        closed_at = NOW(),
        closed_by = p_closed_by
    WHERE id = p_period_id;
END;
$$ LANGUAGE plpgsql;
