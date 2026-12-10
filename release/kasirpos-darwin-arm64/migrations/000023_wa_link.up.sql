-- ============================================================
-- WA TEMPLATES (template pesan WhatsApp)
-- Pendekatan: deep link wa.me, bukan WhatsApp Business API
-- ============================================================
CREATE TABLE wa_templates (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(50) UNIQUE NOT NULL,
        -- 'invoice_created','payment_reminder','order_ready',
        -- 'daily_closing_report','stock_low_alert','customer_order_created',
        -- 'customer_order_shipped','customer_order_delivered','customer_review_reply'
    name VARCHAR(100) NOT NULL,
    category VARCHAR(20) NOT NULL
        CHECK (category IN ('transaction','reminder','report','marketing')),

    message_template TEXT NOT NULL,
        -- Placeholder: {{customer_name}}, {{invoice_no}}, {{total}},
        -- {{due_date}}, {{pdf_url}}, {{image_url}}, {{store_name}}, dll

    attachment_type VARCHAR(20) DEFAULT 'none'
        CHECK (attachment_type IN ('none','image','pdf')),

    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- ============================================================
-- WA LINK LOGS (riwayat generate link)
-- ============================================================
CREATE TABLE wa_link_logs (
    id BIGSERIAL PRIMARY KEY,
    template_code VARCHAR(50),
    reference_type VARCHAR(50),
    reference_id BIGINT,

    recipient_name VARCHAR(255),
    recipient_phone VARCHAR(20) NOT NULL,          -- format: 628xxx
    message_content TEXT NOT NULL,                 -- hasil render placeholder

    attachment_url TEXT,
    attachment_type VARCHAR(20),

    wa_link TEXT NOT NULL,                         -- URL wa.me yang dihasilkan

    generated_by BIGINT REFERENCES users(id),
    generated_at TIMESTAMPTZ DEFAULT NOW(),
    clicked_at TIMESTAMPTZ,
    note TEXT
);

CREATE INDEX idx_wa_logs_reference
    ON wa_link_logs(reference_type, reference_id);
CREATE INDEX idx_wa_logs_phone ON wa_link_logs(recipient_phone);
CREATE INDEX idx_wa_logs_generated ON wa_link_logs(generated_at DESC);
CREATE INDEX idx_wa_logs_template ON wa_link_logs(template_code);
