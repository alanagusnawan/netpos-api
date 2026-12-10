-- ============================================================
-- ATTACHMENTS (upload dokumen: PO PDF, kontrak, bukti transfer)
-- ============================================================
CREATE TABLE attachments (
    id BIGSERIAL PRIMARY KEY,
    entity_type VARCHAR(50) NOT NULL,
        -- 'purchase_order', 'transaction', 'customer', 'supplier',
        -- 'expense', 'journal_entry', 'product'
    entity_id BIGINT NOT NULL,

    file_name VARCHAR(255) NOT NULL,
    file_path TEXT NOT NULL,
    file_size BIGINT,
    mime_type VARCHAR(100),
    checksum VARCHAR(64),          -- SHA-256 untuk integrity

    description TEXT,
    uploaded_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_attach_entity
    ON attachments(entity_type, entity_id);
CREATE INDEX idx_attach_created ON attachments(created_at DESC);
