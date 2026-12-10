-- ============================================================
-- PROMOTIONS
-- ============================================================
CREATE TABLE promotions (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    code VARCHAR(50) UNIQUE,           -- voucher code
    type discount_type NOT NULL,
    value NUMERIC(14,2),               -- % atau nominal
    min_purchase NUMERIC(14,2) DEFAULT 0,
    max_discount NUMERIC(14,2),
    buy_qty INT,                       -- untuk buy_x_get_y
    get_qty INT,
    applies_to_all BOOLEAN DEFAULT FALSE,
    member_only BOOLEAN DEFAULT FALSE,
    usage_limit INT,
    usage_per_customer INT,
    used_count INT DEFAULT 0,
    start_date TIMESTAMPTZ NOT NULL,
    end_date TIMESTAMPTZ NOT NULL,
    days_of_week INT[],                -- [1..7]
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_promotions_active 
    ON promotions(is_active, start_date, end_date) 
    WHERE is_active = TRUE;

-- ============================================================
-- PROMOTION ITEMS (produk yang ikut promo)
-- ============================================================
CREATE TABLE promotion_items (
    promotion_id BIGINT REFERENCES promotions(id) ON DELETE CASCADE,
    product_id BIGINT REFERENCES products(id) ON DELETE CASCADE,
    PRIMARY KEY (promotion_id, product_id)
);

-- ============================================================
-- PROMOTION REDEMPTIONS (riwayat penggunaan)
-- ============================================================
CREATE TABLE promotion_redemptions (
    id BIGSERIAL PRIMARY KEY,
    promotion_id BIGINT NOT NULL REFERENCES promotions(id),
    customer_id BIGINT REFERENCES customers(id),
    transaction_id BIGINT,
    discount_amount NUMERIC(14,2) NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- PRICE LISTS (harga khusus per tier/langganan)
-- ============================================================
CREATE TABLE price_lists (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    customer_tier customer_tier,
    is_active BOOLEAN DEFAULT TRUE,
    valid_from TIMESTAMPTZ,
    valid_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE price_list_items (
    id BIGSERIAL PRIMARY KEY,
    price_list_id BIGINT NOT NULL REFERENCES price_lists(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id BIGINT REFERENCES product_variants(id),
    price NUMERIC(14,2) NOT NULL,
    min_qty INT DEFAULT 1,
    UNIQUE (price_list_id, product_id, variant_id, min_qty)
);

CREATE TABLE customer_price_lists (
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    price_list_id BIGINT NOT NULL REFERENCES price_lists(id) ON DELETE CASCADE,
    PRIMARY KEY (customer_id, price_list_id)
);

-- ============================================================
-- GIFT CARDS
-- ============================================================
CREATE TABLE gift_cards (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(50) UNIQUE NOT NULL,
    initial_balance NUMERIC(14,2) NOT NULL,
    balance NUMERIC(14,2) NOT NULL CHECK (balance >= 0),
    expires_at TIMESTAMPTZ,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- PRODUCT BUNDLES (paket hemat)
-- ============================================================
CREATE TABLE product_bundles (
    id BIGSERIAL PRIMARY KEY,
    bundle_product_id BIGINT UNIQUE NOT NULL 
        REFERENCES products(id) ON DELETE CASCADE,
    bundle_price NUMERIC(14,2) NOT NULL CHECK (bundle_price >= 0),
    start_date DATE,
    end_date DATE,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE product_bundle_items (
    id BIGSERIAL PRIMARY KEY,
    bundle_id BIGINT NOT NULL REFERENCES product_bundles(id) ON DELETE CASCADE,
    component_product_id BIGINT NOT NULL REFERENCES products(id),
    component_variant_id BIGINT REFERENCES product_variants(id),
    qty INT NOT NULL DEFAULT 1 CHECK (qty > 0)
);

CREATE INDEX idx_bundle_items_bundle ON product_bundle_items(bundle_id);
