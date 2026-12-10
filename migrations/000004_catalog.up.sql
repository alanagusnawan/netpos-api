-- ============================================================
-- PRODUCTS (dengan harga retail/member/grosir)
-- ============================================================
CREATE TABLE products (
    id BIGSERIAL PRIMARY KEY,
    sku VARCHAR(100) UNIQUE NOT NULL,
    name VARCHAR(255) NOT NULL,
    short_name VARCHAR(100),
    
    category_id BIGINT REFERENCES categories(id) ON DELETE SET NULL,
    brand_id BIGINT REFERENCES brands(id) ON DELETE SET NULL,
    
    unit_id BIGINT NOT NULL REFERENCES units(id),
    secondary_unit_id BIGINT REFERENCES units(id),
    is_weight_based BOOLEAN DEFAULT FALSE,
    weight_step NUMERIC(10,3) DEFAULT 0.001,
    
    -- Harga
    price NUMERIC(14,2) NOT NULL CHECK (price >= 0),
    cost NUMERIC(14,2) NOT NULL DEFAULT 0,
    member_price NUMERIC(14,2),
    wholesale_price NUMERIC(14,2),
    min_wholesale_qty INT DEFAULT 0,
    wholesale_unit_id BIGINT REFERENCES units(id),
    
    -- Pajak
    is_taxable BOOLEAN DEFAULT TRUE,
    tax_rate NUMERIC(5,2),
    tax_rate_id BIGINT,   -- FK di 000032_tax
    
    -- Stok
    track_stock BOOLEAN DEFAULT TRUE,
    stock INT NOT NULL DEFAULT 0 CHECK (stock >= 0),
    reserved_stock INT NOT NULL DEFAULT 0 CHECK (reserved_stock >= 0),
    weight_stock NUMERIC(14,3) DEFAULT 0,
    low_stock_threshold INT DEFAULT 5,
    reorder_point INT DEFAULT 0,
    
    -- Batch
    has_batch BOOLEAN DEFAULT FALSE,
    shelf_life_days INT,
    storage_note TEXT,
    
    -- Meta
    is_active BOOLEAN DEFAULT TRUE,
    is_featured BOOLEAN DEFAULT FALSE,
    image_url TEXT,
    tags TEXT[] DEFAULT '{}',
    metadata JSONB DEFAULT '{}'::jsonb,
    
    -- Full-text search
    search_text tsvector GENERATED ALWAYS AS (
        to_tsvector('simple', coalesce(name,'') || ' ' || coalesce(sku,''))
    ) STORED,
    
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX idx_products_category ON products(category_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_products_search ON products USING GIN(search_text);
CREATE INDEX idx_products_name_trgm ON products USING GIN(name gin_trgm_ops);
CREATE INDEX idx_products_active ON products(is_active) 
    WHERE is_active = TRUE AND deleted_at IS NULL;
CREATE INDEX idx_products_low_stock ON products(stock) 
    WHERE track_stock = TRUE AND deleted_at IS NULL AND stock <= low_stock_threshold;

-- ============================================================
-- PRODUCT BARCODES (multi-barcode per produk)
-- ============================================================
CREATE TABLE product_barcodes (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    barcode VARCHAR(100) UNIQUE NOT NULL,
    label VARCHAR(50),   -- 'satuan', 'pack', 'promo'
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_product_barcodes_barcode ON product_barcodes(barcode);
CREATE INDEX idx_product_barcodes_product ON product_barcodes(product_id);

-- ============================================================
-- PRODUCT VARIANTS (ukuran, merk)
-- ============================================================
CREATE TABLE product_variants (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    sku VARCHAR(100) UNIQUE,
    name VARCHAR(100) NOT NULL,
    price_adjustment NUMERIC(14,2) DEFAULT 0,
    stock INT NOT NULL DEFAULT 0 CHECK (stock >= 0),
    barcode VARCHAR(100) UNIQUE,
    is_active BOOLEAN DEFAULT TRUE,
    UNIQUE (product_id, name)
);

-- ============================================================
-- PRODUCT EMBEDDINGS (ONNX vector)
-- ============================================================
CREATE TABLE product_embeddings (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    angle_label TEXT DEFAULT 'front',       -- 'front', 'side', 'top'
    embedding vector(576) NOT NULL,          -- MobileNetV3-Small output
    model_version TEXT DEFAULT 'vision_model_int8',
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_embeddings_product ON product_embeddings(product_id);

-- Setelah >5000 baris, baru buat index ivfflat:
-- CREATE INDEX idx_embeddings_vec ON product_embeddings
-- USING ivfflat (embedding vector_cosine_ops) WITH (lists = 100);

-- ============================================================
-- PRODUCT IMAGES (multi-foto)
-- ============================================================
CREATE TABLE product_images (
    id BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id BIGINT REFERENCES product_variants(id) ON DELETE CASCADE,
    image_url TEXT NOT NULL,
    label VARCHAR(50),         -- 'front', 'back', 'package'
    alt_text VARCHAR(255),
    sort_order INT DEFAULT 0,
    is_primary BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_product_images_product ON product_images(product_id, sort_order);
CREATE UNIQUE INDEX uq_product_primary_image 
    ON product_images(product_id, COALESCE(variant_id, 0)) 
    WHERE is_primary = TRUE;

-- ============================================================
-- TRIGGER
-- ============================================================
CREATE TRIGGER trg_products_updated 
    BEFORE UPDATE ON products 
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
