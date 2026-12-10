-- ============================================================
-- CUSTOMERS
-- ============================================================
CREATE TABLE customers (
    id BIGSERIAL PRIMARY KEY,
    member_code VARCHAR(50) UNIQUE,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255) UNIQUE,
    phone VARCHAR(20) UNIQUE,
    address TEXT,
    birth_date DATE,
    gender VARCHAR(10),
    
    -- Loyalty
    loyalty_points INT DEFAULT 0 CHECK (loyalty_points >= 0),
    total_spent NUMERIC(14,2) DEFAULT 0,
    total_transactions INT DEFAULT 0,
    tier customer_tier DEFAULT 'bronze',
    
    -- Kredit (untuk grosir)
    credit_limit NUMERIC(14,2) DEFAULT 0 CHECK (credit_limit >= 0),
    payment_terms_days INT DEFAULT 0,
    current_debt NUMERIC(14,2) DEFAULT 0 CHECK (current_debt >= 0),
    
    -- Meta
    tags TEXT[] DEFAULT '{}',
    metadata JSONB DEFAULT '{}'::jsonb,
    is_active BOOLEAN DEFAULT TRUE,
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_customers_phone ON customers(phone) WHERE phone IS NOT NULL;
CREATE INDEX idx_customers_member ON customers(member_code) WHERE member_code IS NOT NULL;

-- ============================================================
-- CUSTOMER ADDRESSES (multi-alamat, untuk grosir)
-- ============================================================
CREATE TABLE customer_addresses (
    id BIGSERIAL PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    label VARCHAR(50) NOT NULL,        -- 'Toko Utama', 'Gudang', 'Cabang A'
    recipient_name VARCHAR(255) NOT NULL,
    phone VARCHAR(20),
    address TEXT NOT NULL,
    province VARCHAR(100),
    city VARCHAR(100),
    district VARCHAR(100),
    postal_code VARCHAR(10),
    latitude NUMERIC(10,7),
    longitude NUMERIC(10,7),
    is_default BOOLEAN DEFAULT FALSE,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_cust_addr_customer 
    ON customer_addresses(customer_id) 
    WHERE is_active = TRUE;
CREATE UNIQUE INDEX uq_cust_addr_default 
    ON customer_addresses(customer_id) 
    WHERE is_default = TRUE;

-- ============================================================
-- LOYALTY TRANSACTIONS (riwayat poin)
-- ============================================================
CREATE TABLE loyalty_transactions (
    id BIGSERIAL PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    points INT NOT NULL,               -- + earn, - redeem
    type VARCHAR(20) NOT NULL 
        CHECK (type IN ('earn','redeem','adjust','expire')),
    reference_type VARCHAR(50),
    reference_id BIGINT,
    description TEXT,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_loyalty_customer 
    ON loyalty_transactions(customer_id, created_at DESC);

-- ============================================================
-- LOYALTY RULES (aturan earn/redeem/tier)
-- ============================================================
CREATE TABLE loyalty_rules (
    id BIGSERIAL PRIMARY KEY,
    rule_type VARCHAR(20) NOT NULL 
        CHECK (rule_type IN ('earn','redeem','tier_upgrade')),
    name VARCHAR(255) NOT NULL,
    description TEXT,
    
    -- Earn rule
    amount_spent NUMERIC(14,2),
    points_earned INT,
    
    -- Redeem rule
    points_cost INT,
    reward_type VARCHAR(20) 
        CHECK (reward_type IN ('discount','free_product','cashback')),
    reward_value NUMERIC(14,2),
    reward_product_id BIGINT REFERENCES products(id),
    
    -- Tier rule
    tier customer_tier,
    min_total_spent NUMERIC(14,2),
    min_total_transactions INT,
    
    is_active BOOLEAN DEFAULT TRUE,
    valid_from DATE,
    valid_until DATE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- STORE CREDITS (saldo refund yang bisa dipakai lagi)
-- ============================================================
CREATE TABLE store_credits (
    id BIGSERIAL PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES customers(id),
    code VARCHAR(50) UNIQUE NOT NULL,
    balance NUMERIC(14,2) NOT NULL DEFAULT 0 CHECK (balance >= 0),
    expires_at TIMESTAMPTZ,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);
