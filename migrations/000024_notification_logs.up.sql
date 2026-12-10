-- ============================================================
-- NOTIFICATION LOGS (multi-channel: WA link, email, SMS, push, in-app)
-- ============================================================
CREATE TABLE notification_logs (
    id BIGSERIAL PRIMARY KEY,
    channel VARCHAR(20) NOT NULL
        CHECK (channel IN ('wa_link','email','sms','push','in_app')),
    template_code VARCHAR(50),

    recipient VARCHAR(255),                        -- phone / email / device token
    content TEXT,
    attachment_url TEXT,

    status VARCHAR(20) DEFAULT 'pending'
        CHECK (status IN ('pending','sent','delivered','failed','clicked')),
    external_id VARCHAR(255),                      -- message ID dari gateway
    error_message TEXT,

    -- Reference
    reference_type VARCHAR(50),
    reference_id BIGINT,

    -- Timestamps
    sent_at TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ,
    clicked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_notif_logs_reference
    ON notification_logs(reference_type, reference_id);
CREATE INDEX idx_notif_logs_channel
    ON notification_logs(channel, created_at DESC);
CREATE INDEX idx_notif_logs_status
    ON notification_logs(status, created_at DESC)
    WHERE status IN ('pending','failed');
