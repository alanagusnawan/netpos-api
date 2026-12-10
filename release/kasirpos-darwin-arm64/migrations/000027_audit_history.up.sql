-- ============================================================
-- PRODUCT PRICE HISTORY (audit perubahan harga)
-- ============================================================
CREATE TABLE product_price_history (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id BIGINT REFERENCES product_variants(id),

    old_price NUMERIC(14,2),
    new_price NUMERIC(14,2) NOT NULL,
    old_cost NUMERIC(14,2),
    new_cost NUMERIC(14,2),
    old_member_price NUMERIC(14,2),
    new_member_price NUMERIC(14,2),
    old_wholesale_price NUMERIC(14,2),
    new_wholesale_price NUMERIC(14,2),

    changed_by BIGINT REFERENCES users(id),
    reason VARCHAR(255),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_pph_product
    ON product_price_history(product_id, created_at DESC);

-- ============================================================
-- CUSTOMER CREDIT HISTORY (audit perubahan limit kredit)
-- ============================================================
CREATE TABLE customer_credit_history (
    id BIGSERIAL PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,

    old_limit NUMERIC(14,2),
    new_limit NUMERIC(14,2) NOT NULL,
    old_terms_days INT,
    new_terms_days INT,

    changed_by BIGINT REFERENCES users(id),
    reason TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_cch_customer
    ON customer_credit_history(customer_id, created_at DESC);

-- ============================================================
-- TRIGGER: auto-log perubahan harga
-- ============================================================
CREATE OR REPLACE FUNCTION log_price_change()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.price != NEW.price
       OR OLD.cost != NEW.cost
       OR COALESCE(OLD.member_price, 0) != COALESCE(NEW.member_price, 0)
       OR COALESCE(OLD.wholesale_price, 0) != COALESCE(NEW.wholesale_price, 0) THEN

        INSERT INTO product_price_history (
            product_id, old_price, new_price,
            old_cost, new_cost,
            old_member_price, new_member_price,
            old_wholesale_price, new_wholesale_price,
            changed_by
        ) VALUES (
            NEW.id, OLD.price, NEW.price,
            OLD.cost, NEW.cost,
            OLD.member_price, NEW.member_price,
            OLD.wholesale_price, NEW.wholesale_price,
            -- Go set current_setting('app.user_id') sebelum UPDATE
            COALESCE(current_setting('app.user_id', TRUE)::bigint, NULL)
        );
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_product_price_history
    AFTER UPDATE ON products
    FOR EACH ROW EXECUTE FUNCTION log_price_change();

-- ============================================================
-- TRIGGER: auto-log perubahan limit kredit
-- ============================================================
CREATE OR REPLACE FUNCTION log_credit_change()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.credit_limit != NEW.credit_limit
       OR OLD.payment_terms_days != NEW.payment_terms_days THEN

        INSERT INTO customer_credit_history (
            customer_id, old_limit, new_limit,
            old_terms_days, new_terms_days, changed_by
        ) VALUES (
            NEW.id, OLD.credit_limit, NEW.credit_limit,
            OLD.payment_terms_days, NEW.payment_terms_days,
            COALESCE(current_setting('app.user_id', TRUE)::bigint, NULL)
        );
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_customer_credit_history
    AFTER UPDATE ON customers
    FOR EACH ROW EXECUTE FUNCTION log_credit_change();
