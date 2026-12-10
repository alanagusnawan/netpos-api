-- ============================================================
-- NOTIFICATIONS (in-app untuk staff & customer)
-- ============================================================
CREATE TABLE notifications (
    id BIGSERIAL PRIMARY KEY,

    -- Target: user spesifik OR role (broadcast)
    user_id BIGINT REFERENCES users(id) ON DELETE CASCADE,
    role user_role,

    -- Scope
    store_id BIGINT REFERENCES stores(id),
    warehouse_id BIGINT REFERENCES warehouses(id),

    -- Content
    type VARCHAR(50) NOT NULL,
        -- 'low_stock','expiry_warning','expiry_critical',
        -- 'due_date_ar','due_date_ap','transfer_pending',
        -- 'fulfillment_pending','shift_anomaly','system'
    severity VARCHAR(20) NOT NULL DEFAULT 'info'
        CHECK (severity IN ('info','warning','critical')),
    title VARCHAR(255) NOT NULL,
    message TEXT,
    action_url VARCHAR(500),          -- deep link

    -- Reference
    reference_type VARCHAR(50),
    reference_id BIGINT,

    -- Status
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    read_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_notif_user_unread
    ON notifications(user_id, created_at DESC)
    WHERE is_read = FALSE;
CREATE INDEX idx_notif_role_unread
    ON notifications(role, created_at DESC)
    WHERE is_read = FALSE AND user_id IS NULL;
CREATE INDEX idx_notif_reference
    ON notifications(reference_type, reference_id);
CREATE INDEX idx_notif_type
    ON notifications(type, created_at DESC);

-- ============================================================
-- FUNCTION: mark notification as read
-- ============================================================
CREATE OR REPLACE FUNCTION mark_notification_read(p_id BIGINT, p_user_id BIGINT)
RETURNS void AS $$
BEGIN
    UPDATE notifications
    SET is_read = TRUE, read_at = NOW()
    WHERE id = p_id
      AND (
          user_id = p_user_id
          OR (user_id IS NULL AND role = (
              SELECT role FROM users WHERE id = p_user_id
          ))
      );
END;
$$ LANGUAGE plpgsql;
