-- ============================================================
-- PRODUCT ATTRIBUTES (atribut fleksibel: halal, bpom, import)
-- ============================================================
CREATE TABLE product_attributes (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(50) UNIQUE NOT NULL,       -- 'halal', 'bpom', 'import'
    name VARCHAR(100) NOT NULL,
    data_type VARCHAR(20) NOT NULL DEFAULT 'boolean'
        CHECK (data_type IN ('boolean','text','number','date','enum')),

    options JSONB,                          -- untuk enum: ["Halal","Non-Halal"]
    unit VARCHAR(20),                       -- untuk number: "gram", "cm"

    is_filterable BOOLEAN DEFAULT TRUE,
    is_required BOOLEAN DEFAULT FALSE,
    sort_order INT DEFAULT 0,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- PRODUCT ATTRIBUTE VALUES (nilai per produk)
-- ============================================================
CREATE TABLE product_attribute_values (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    attribute_id BIGINT NOT NULL REFERENCES product_attributes(id) ON DELETE CASCADE,

    value_text TEXT,
    value_number NUMERIC(14,4),
    value_boolean BOOLEAN,
    value_date DATE,

    UNIQUE (product_id, attribute_id),
    CONSTRAINT chk_pav_value CHECK (
        (value_text IS NOT NULL) OR
        (value_number IS NOT NULL) OR
        (value_boolean IS NOT NULL) OR
        (value_date IS NOT NULL)
    )
);

CREATE INDEX idx_pav_product ON product_attribute_values(product_id);
CREATE INDEX idx_pav_attribute ON product_attribute_values(attribute_id);
CREATE INDEX idx_pav_text
    ON product_attribute_values(attribute_id, value_text)
    WHERE value_text IS NOT NULL;
CREATE INDEX idx_pav_boolean
    ON product_attribute_values(attribute_id, value_boolean)
    WHERE value_boolean IS NOT NULL;
