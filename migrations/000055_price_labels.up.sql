ALTER TABLE products
    ADD COLUMN IF NOT EXISTS label_printed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS price_changed_at TIMESTAMPTZ;

CREATE OR REPLACE FUNCTION fn_products_track_price_change()
RETURNS TRIGGER AS $$
BEGIN
    IF (NEW.price IS DISTINCT FROM OLD.price)
       OR (NEW.wholesale_price IS DISTINCT FROM OLD.wholesale_price)
       OR (NEW.member_price IS DISTINCT FROM OLD.member_price) THEN
        NEW.price_changed_at := NOW();
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_products_price_changed ON products;
CREATE TRIGGER trg_products_price_changed
    BEFORE UPDATE ON products
    FOR EACH ROW
    EXECUTE FUNCTION fn_products_track_price_change();

CREATE INDEX IF NOT EXISTS idx_products_label_printed
    ON products(label_printed_at)
    WHERE deleted_at IS NULL AND is_active = TRUE;
