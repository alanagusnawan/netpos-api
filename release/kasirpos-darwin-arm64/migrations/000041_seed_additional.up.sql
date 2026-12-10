-- ============================================================
-- PAYMENT METHODS
-- ============================================================
INSERT INTO payment_methods (code, name, category, coa_id, gateway_fee_percent, sort_order) VALUES
    ('cash',         'Tunai',         'cash',     (SELECT id FROM chart_of_accounts WHERE account_code='1000'), 0,   1),
    ('qris',         'QRIS',          'ewallet',  (SELECT id FROM chart_of_accounts WHERE account_code='1000'), 0.7, 2),
    ('debit',        'Kartu Debit',   'card',     (SELECT id FROM chart_of_accounts WHERE account_code='1000'), 1.5, 3),
    ('credit',       'Kartu Kredit',  'credit',   (SELECT id FROM chart_of_accounts WHERE account_code='1000'), 2.5, 4),
    ('gopay',        'GoPay',         'ewallet',  (SELECT id FROM chart_of_accounts WHERE account_code='1000'), 2.0, 5),
    ('ovo',          'OVO',           'ewallet',  (SELECT id FROM chart_of_accounts WHERE account_code='1000'), 2.0, 6),
    ('dana',         'DANA',          'ewallet',  (SELECT id FROM chart_of_accounts WHERE account_code='1000'), 2.0, 7),
    ('transfer',     'Transfer Bank', 'transfer', (SELECT id FROM chart_of_accounts WHERE account_code='1000'), 0,   8),
    ('store_credit', 'Saldo Toko',    'credit',   (SELECT id FROM chart_of_accounts WHERE account_code='2000'), 0,   9);

-- ============================================================
-- ACCOUNT MAPPINGS (untuk auto-journal)
-- ============================================================
INSERT INTO account_mappings (event_type, debit_account_id, credit_account_id) VALUES
    ('sale_cash',        (SELECT id FROM chart_of_accounts WHERE account_code='1000'), (SELECT id FROM chart_of_accounts WHERE account_code='4000')),
    ('sale_tempo',       (SELECT id FROM chart_of_accounts WHERE account_code='1100'), (SELECT id FROM chart_of_accounts WHERE account_code='4000')),
    ('sale_hpp',         (SELECT id FROM chart_of_accounts WHERE account_code='5000'), (SELECT id FROM chart_of_accounts WHERE account_code='1200')),
    ('customer_payment', (SELECT id FROM chart_of_accounts WHERE account_code='1000'), (SELECT id FROM chart_of_accounts WHERE account_code='1100')),
    ('supplier_payment', (SELECT id FROM chart_of_accounts WHERE account_code='2000'), (SELECT id FROM chart_of_accounts WHERE account_code='1000'));

-- ============================================================
-- FEATURE FLAGS
-- ============================================================
INSERT INTO feature_flags (code, name, default_enabled) VALUES
    ('fulfillment',       'Fulfillment / Picking',        FALSE),
    ('wholesale_price',   'Harga Grosir',                  FALSE),
    ('tempo_payment',     'Pembayaran Tempo',              FALSE),
    ('delivery',          'Pengiriman',                    FALSE),
    ('loyalty',           'Program Loyalty',               TRUE),
    ('wa_link',           'WhatsApp Deep Link',            TRUE),
    ('batch_tracking',    'Tracking Batch/Expired',        TRUE),
    ('multi_warehouse',   'Multi Gudang',                  FALSE),
    ('customer_app',      'Aplikasi Pelanggan',            FALSE),
    ('customer_wishlist', 'Wishlist Pelanggan',            TRUE),
    ('customer_reviews',  'Review Produk',                 TRUE),
    ('customer_otp_login','Login via OTP',                 TRUE),
    ('customer_push_notif','Push Notification',            FALSE);

-- ============================================================
-- DOCUMENT SEQUENCES (format Indonesia)
-- ============================================================
INSERT INTO document_sequences (document_type, prefix, format_pattern, reset_period) VALUES
    ('tax_invoice',    'FP', 'FP-{year}{month}-{number:6}', 'yearly'),
    ('delivery_note',  'SJ', 'SJ-{date}-{number:4}',        'daily'),
    ('invoice_grosir', 'IG', 'IG-{date}-{number:5}',        'daily');

-- ============================================================
-- QUICK CASH BUTTONS (default untuk store 1)
-- ============================================================
INSERT INTO quick_cash_buttons (store_id, label, amount, sort_order) VALUES
    (1, 'Uang Pas', 0,      1),
    (1, '50rb',     50000,  2),
    (1, '100rb',    100000, 3),
    (1, '200rb',    200000, 4);

-- ============================================================
-- BUSINESS HOURS (Senin-Minggu 08:00-22:00)
-- ============================================================
INSERT INTO business_hours (store_id, day_of_week, open_time, close_time) VALUES
    (1, 1, '08:00', '22:00'),
    (1, 2, '08:00', '22:00'),
    (1, 3, '08:00', '22:00'),
    (1, 4, '08:00', '22:00'),
    (1, 5, '08:00', '22:00'),
    (1, 6, '08:00', '22:00'),
    (1, 7, '08:00', '22:00');

-- ============================================================
-- NOTIFICATION PREFERENCES + USER PREFERENCES (untuk admin id=1)
-- ============================================================
INSERT INTO notification_preferences (user_id, notification_type) VALUES
    (1, 'low_stock'),
    (1, 'expiry_warning'),
    (1, 'due_date');

INSERT INTO user_preferences (user_id, default_warehouse_id, default_page) VALUES
    (1, 1, '/dashboard');
