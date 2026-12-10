-- ============================================================
-- 1. SEQUENCES (17 sequence definitions)
-- ============================================================
INSERT INTO sequences (code, prefix, format_pattern, reset_period) VALUES
    ('invoice',       'INV',  '{prefix}-{date}-{number:6}',    'daily'),
    ('po',            'PO',   '{prefix}-{date}-{number:4}',    'monthly'),
    ('transfer',      'TRF',  '{prefix}-{date}-{number:4}',    'monthly'),
    ('return',        'RTR',  '{prefix}-{date}-{number:4}',    'monthly'),
    ('opname',        'OPN',  '{prefix}-{date}-{number:3}',    'monthly'),
    ('fulfillment',   'FF',   '{prefix}-{date}-{number:4}',    'daily'),
    ('goods_receipt', 'GRN',  '{prefix}-{date}-{number:4}',    'monthly'),
    ('journal',       'JU',   'JU-{year}{month}-{number:5}',   'monthly'),
    ('expense',       'EXP',  '{prefix}-{date}-{number:4}',    'monthly'),
    ('customer_pay',  'CR',   '{prefix}-{date}-{number:4}',    'monthly'),
    ('supplier_pay',  'CP',   '{prefix}-{date}-{number:4}',    'monthly'),
    ('tax_invoice',   'FP',   '{prefix}-{year}{month}-{number:6}', 'monthly'),
    ('daily_closing', 'CLS',  '{prefix}-{date}-{number:3}',    'daily'),
    ('adjustment_request', 'ADJ', '{prefix}-{date}-{number:3}', 'daily'),
    ('price_change',  'PCR',  '{prefix}-{date}-{number:3}',    'daily'),
    ('data_request',  'DRQ',  '{prefix}-{date}-{number:3}',    'daily'),
    ('notification_batch', 'NB', '{prefix}-{date}-{number:3}', 'daily'),
    ('customer_order','CO',   '{prefix}-{date}-{number:5}',    'daily'),
    ('void_transaction','VOID','{prefix}-{date}-{number:4}',   'daily');

-- Tabel sequences (dibuat di 000039, tapi harus ada dulu sebelum seed ini)
-- Jika Anda jalankan migrasi 000036 SEBELUM 000039, skip bagian ini.
-- Jalankan migrasi 000039 dulu, baru 000036.

-- ============================================================
-- 2. STORE + WAREHOUSES
-- ============================================================
INSERT INTO stores (name, address)
VALUES ('Toko Utama', 'Alamat toko');

INSERT INTO warehouses (code, name, type, store_id, is_default, is_sellable) VALUES
    ('WH-DISPLAY', 'Display Toko', 'store', 1, TRUE, TRUE),
    ('WH-BACK', 'Gudang Belakang', 'warehouse', 1, FALSE, FALSE);

-- ============================================================
-- 3. ADMIN USER (WAJIB ganti firebase_uid setelah login pertama!)
-- ============================================================
INSERT INTO users (firebase_uid, email, name, role, store_id, default_warehouse_id)
VALUES (
    'GANTI_DENGAN_FIREBASE_UID_DARI_CONSOLE',
    'admin@toko.com',
    'Administrator',
    'admin',
    1,
    1
);

-- ============================================================
-- 4. UNITS (satuan dasar)
-- ============================================================
-- Base units (tanpa konversi)
INSERT INTO units (code, name, symbol, type, is_decimal, sort_order) VALUES
    ('pcs',   'Pieces',    'pcs',   'count',  FALSE, 1),
    ('kg',    'Kilogram',  'kg',    'weight', TRUE,  2),
    ('gram',  'Gram',      'g',     'weight', TRUE,  3),
    ('liter', 'Liter',     'L',     'volume', TRUE,  4),
    ('ml',    'Mililiter', 'ml',    'volume', TRUE,  5),
    ('meter', 'Meter',     'm',     'length', TRUE,  6);

-- Satuan turunan (dengan konversi ke base)
INSERT INTO units (code, name, symbol, type, base_unit_id, conversion_factor, sort_order) VALUES
    ('box',     'Box',     'box',   'count', (SELECT id FROM units WHERE code='pcs'), 12,  10),
    ('pack',    'Pack',    'pack',  'count', (SELECT id FROM units WHERE code='pcs'), 6,   11),
    ('lusin',   'Lusin',   'lusin', 'count', (SELECT id FROM units WHERE code='pcs'), 12,  12),
    ('kodi',    'Kodi',    'kodi',  'count', (SELECT id FROM units WHERE code='pcs'), 20,  13),
    ('rim',     'Rim',     'rim',   'count', (SELECT id FROM units WHERE code='pcs'), 500, 14),
    ('slop',    'Slop',    'slop',  'count', (SELECT id FROM units WHERE code='pack'), 10, 15),
    ('dus',     'Dus',     'dus',   'count', (SELECT id FROM units WHERE code='pcs'), 1,   16),
    ('sak',     'Sak',     'sak',   'count', (SELECT id FROM units WHERE code='kg'), 25,   17),
    ('karung',  'Karung',  'krg',   'count', (SELECT id FROM units WHERE code='kg'), 50,   18),
    ('botol',   'Botol',   'btl',   'count', (SELECT id FROM units WHERE code='pcs'), 1,   20),
    ('kaleng',  'Kaleng',  'klg',   'count', (SELECT id FROM units WHERE code='pcs'), 1,   21),
    ('sachet',  'Sachet',  'sct',   'count', (SELECT id FROM units WHERE code='pcs'), 1,   22),
    ('tube',    'Tube',    'tube',  'count', (SELECT id FROM units WHERE code='pcs'), 1,   23),
    ('roll',    'Roll',    'roll',  'count', (SELECT id FROM units WHERE code='pcs'), 1,   24),
    ('lembar',  'Lembar',  'lbr',   'count', (SELECT id FROM units WHERE code='pcs'), 1,   25),
    ('bungkus', 'Bungkus', 'bks',   'count', (SELECT id FROM units WHERE code='pcs'), 1,   26);

-- ============================================================
-- 5. CATEGORIES (13 kategori umum)
-- ============================================================
INSERT INTO categories (name, sort_order) VALUES
    ('Minuman', 1),
    ('Makanan', 2),
    ('Snack', 3),
    ('Sembako', 4),
    ('Perawatan Diri', 5),
    ('Kebersihan', 6),
    ('Rokok', 7),
    ('Obat-obatan', 8),
    ('ATK', 9),
    ('Bayi & Anak', 10),
    ('Rumah Tangga', 11),
    ('Frozen Food', 12),
    ('Lain-lain', 99);

-- ============================================================
-- 6. BRANDS (19 brand populer Indonesia)
-- ============================================================
INSERT INTO brands (name) VALUES
    ('Indofood'), ('Wings Food'), ('Mayora'), ('GarudaFood'),
    ('Unilever'), ('P&G'), ('Sinar Mas'), ('Wings Care'),
    ('Aqua'), ('Coca-Cola'), ('Indomilk'), ('Ultra Jaya'),
    ('Sampoerna'), ('Gudang Garam'), ('Djarum'), ('Bentoel'),
    ('Kalbe'), ('Sanbe'), ('Lain-lain');

-- ============================================================
-- 7. CHART OF ACCOUNTS (19 akun standar)
-- ============================================================
INSERT INTO chart_of_accounts (account_code, account_name, account_type, normal_balance) VALUES
    ('1000', 'Kas', 'asset', 'debit'),
    ('1010', 'Kas Kecil', 'asset', 'debit'),
    ('1100', 'Piutang Usaha', 'asset', 'debit'),
    ('1200', 'Persediaan Barang Dagang', 'asset', 'debit'),
    ('1500', 'Peralatan Toko', 'asset', 'debit'),
    ('1510', 'Akumulasi Penyusutan', 'asset', 'credit'),
    ('2000', 'Utang Usaha', 'liability', 'credit'),
    ('2100', 'PPN Keluaran', 'liability', 'credit'),
    ('2200', 'Utang Gaji', 'liability', 'credit'),
    ('3000', 'Modal Pemilik', 'equity', 'credit'),
    ('3100', 'Laba Ditahan', 'equity', 'credit'),
    ('4000', 'Pendapatan Penjualan', 'revenue', 'credit'),
    ('4100', 'Pendapatan Lain-lain', 'revenue', 'credit'),
    ('5000', 'Harga Pokok Penjualan', 'expense', 'debit'),
    ('6000', 'Beban Gaji', 'expense', 'debit'),
    ('6100', 'Beban Sewa', 'expense', 'debit'),
    ('6200', 'Beban Listrik & Air', 'expense', 'debit'),
    ('6300', 'Beban Penyusutan', 'expense', 'debit'),
    ('6900', 'Beban Lain-lain', 'expense', 'debit');

-- ============================================================
-- 8. TAX RATES
-- ============================================================
INSERT INTO tax_rates (code, name, rate, type, coa_id, is_default) VALUES
    ('PPN11', 'PPN 11%', 11.00, 'output',
        (SELECT id FROM chart_of_accounts WHERE account_code='2100'), TRUE),
    ('PPN0', 'PPN 0% (Bebas)', 0.00, 'output', NULL, FALSE);

-- ============================================================
-- 9. EXPENSE CATEGORIES
-- ============================================================
INSERT INTO expense_categories (code, name, account_id) VALUES
    ('GAJI',      'Gaji Karyawan',         (SELECT id FROM chart_of_accounts WHERE account_code='6000')),
    ('SEWA',      'Sewa Tempat',           (SELECT id FROM chart_of_accounts WHERE account_code='6100')),
    ('LISTRIK',   'Listrik & Air',         (SELECT id FROM chart_of_accounts WHERE account_code='6200')),
    ('TRANSPORT', 'Transport & BBM',       (SELECT id FROM chart_of_accounts WHERE account_code='6900')),
    ('PERAWATAN', 'Perawatan & Perbaikan', (SELECT id FROM chart_of_accounts WHERE account_code='6900')),
    ('ATK',       'Alat Tulis Kantor',     (SELECT id FROM chart_of_accounts WHERE account_code='6900')),
    ('LAIN',      'Lain-lain',             (SELECT id FROM chart_of_accounts WHERE account_code='6900'));

-- ============================================================
-- 10. STOCK ADJUSTMENT REASONS
-- ============================================================
INSERT INTO stock_adjustment_reasons (code, name, direction, requires_approval) VALUES
    ('DAMAGED',      'Rusak',                 'decrease', FALSE),
    ('EXPIRED',      'Kedaluwarsa',           'decrease', FALSE),
    ('LOST',         'Hilang',                'decrease', FALSE),
    ('THEFT',        'Pencurian',             'decrease', TRUE),
    ('COUNT_ERROR',  'Selisih Perhitungan',   'both',     FALSE),
    ('FOUND',        'Ditemukan Kembali',     'increase', FALSE),
    ('RETURN_OK',    'Retur Layak Jual',      'increase', FALSE),
    ('OTHER',        'Lain-lain',             'both',     TRUE);

-- ============================================================
-- 11. PRODUCT ATTRIBUTES
-- ============================================================
INSERT INTO product_attributes (code, name, data_type, sort_order) VALUES
    ('halal',       'Halal',              'boolean', 1),
    ('bpom',        'BPOM',               'text',    2),
    ('import',      'Produk Impor',       'boolean', 3),
    ('konsinyasi',  'Konsinyasi',         'boolean', 4),
    ('returnable',  'Bisa Diretur',       'boolean', 5),
    ('warna',       'Warna',              'enum',    6),
    ('ukuran',      'Ukuran',             'text',    7),
    ('berat_gram',  'Berat (gram)',       'number',  8);

-- ============================================================
-- 12. WA TEMPLATES
-- ============================================================
INSERT INTO wa_templates (code, name, category, message_template) VALUES
    ('invoice_created', 'Kirim Invoice', 'transaction',
     'Halo {{customer_name}}, terima kasih telah berbelanja di {{store_name}}.

Invoice: {{invoice_no}}
Total: {{total}}
Tanggal: {{invoice_date}}

Detail: {{pdf_url}}'),

    ('payment_reminder', 'Reminder Pembayaran', 'reminder',
     'Halo {{customer_name}},
Invoice {{invoice_no}} sebesar {{total}} telah jatuh tempo pada {{due_date}}.
Mohon segera diselesaikan pembayarannya.

{{store_name}}'),

    ('order_ready', 'Pesanan Siap', 'transaction',
     'Halo {{customer_name}},
Pesanan {{invoice_no}} sudah siap diambil/dikirim.
Total: {{total}}

{{store_name}}'),

    ('daily_closing_report', 'Laporan Harian', 'report',
     '*Laporan Harian {{store_name}}*
Tanggal: {{report_date}}

Transaksi: {{total_transactions}}
Penjualan: {{total_sales}}
Pengeluaran: {{total_expenses}}
Selisih Kas: {{cash_difference}}

Detail: {{pdf_url}}'),

    ('customer_order_created', 'Order Dibuat (Pelanggan)', 'transaction',
     'Halo {{customer_name}},

Pesanan Anda telah kami terima.
No. Order: {{order_no}}
Total: {{total}}

Terima kasih telah berbelanja di {{store_name}}.'),

    ('customer_order_shipped', 'Order Dikirim', 'transaction',
     'Halo {{customer_name}},

Pesanan {{order_no}} sedang dalam pengiriman.
Kurir: {{courier}}
Estimasi tiba: {{eta}}

{{store_name}}'),

    ('customer_order_delivered', 'Order Diterima', 'transaction',
     'Halo {{customer_name}},

Pesanan {{order_no}} telah diterima.
Terima kasih telah berbelanja.

{{store_name}}'),

    ('customer_review_reply', 'Balasan Review', 'transaction',
     'Halo {{customer_name}},

Terima kasih atas review Anda untuk produk {{product_name}}.
{{reply_message}}

{{store_name}}');

-- ============================================================
-- 13. LOYALTY RULES
-- ============================================================
INSERT INTO loyalty_rules (rule_type, name, amount_spent, points_earned) VALUES
    ('earn', 'Poin standar', 1000, 1);

INSERT INTO loyalty_rules (rule_type, name, points_cost, reward_type, reward_value) VALUES
    ('redeem', 'Tukar 100 poin = Rp10.000', 100, 'discount', 10000);

-- ============================================================
-- 14. SETTINGS (default untuk minimarket)
-- ============================================================
INSERT INTO settings (key, value, description) VALUES
    ('loyalty.points_per_1000', '1', 'Poin per Rp1.000'),
    ('loyalty.redeem_rate', '100', 'Rp per 1 poin'),
    ('pos.auto_print_receipt', 'true', 'Cetak struk otomatis'),
    ('pos.allow_negative_stock', 'false', 'Izinkan stok minus'),
    ('pos.require_customer', 'false', 'Wajib pilih pelanggan'),
    ('pos.show_scan_image', 'true', 'Scan gambar ONNX'),
    ('stock.low_stock_alert', '5', 'Threshold notifikasi stok rendah'),
    ('stock.expiry_alert_days', '30', 'Notif batch mendekati expired'),
    ('tax.default_rate', '11', 'PPN default'),
    ('fulfillment.enabled', 'false', 'Fulfillment aktif'),
    ('fulfillment.mode', '"polling"', 'polling | websocket'),
    ('fulfillment.poll_interval_ms', '3000', 'Interval polling'),
    ('payment.allow_tempo', 'false', 'Izinkan pembayaran tempo'),
    ('price.use_wholesale', 'false', 'Gunakan harga grosir'),
    ('invoice.prefix', '"INV"', 'Prefix nomor invoice'),
    ('customer_app.enabled', 'true', 'Aplikasi pelanggan aktif'),
    ('customer_app.require_otp', 'true', 'Wajib OTP saat daftar'),
    ('customer_app.allow_guest_checkout', 'false', 'Izinkan checkout tanpa login'),
    ('customer_app.review_moderation', 'true', 'Review perlu approval admin'),
    ('customer_app.show_stock', 'true', 'Tampilkan stok di app pelanggan'),
    ('customer_app.min_order_online', '0', 'Minimum order online'),
    ('customer_app.show_wholesale_price', 'false', 'Tampilkan harga grosir'),
    ('customer_app.order_notification_channels', '["in_app","push","wa"]', 'Channel notif'),
    ('receipt.nama_pt', '""', 'Nama PT / Perusahaan pada struk'),
    ('receipt.alamat', '""', 'Alamat toko / perusahaan pada struk'),
    ('receipt.npwp', '""', 'NPWP pada struk (kosongkan jika tidak ada)'),
    ('receipt.telp', '""', 'Nomor telepon layanan konsumen pada struk'),
    ('receipt.email', '""', 'Email layanan konsumen pada struk'),
    ('receipt.url', '""', 'Website / URL info promo pada struk'),
    ('receipt.logo_url', '""', 'URL logo toko di tengah atas struk'),
    ('receipt.paper_width', '"80"', 'Lebar kertas printer thermal (58 atau 80 mm)');

-- ============================================================
-- 15. PERMISSIONS (lengkap)
-- ============================================================
INSERT INTO permissions (code, description) VALUES
    -- Product
    ('product.view',       'Lihat produk'),
    ('product.create',     'Buat produk'),
    ('product.update',     'Edit produk'),
    ('product.delete',     'Hapus produk'),
    -- Category
    ('category.view',      'Lihat kategori'),
    ('category.manage',    'Kelola kategori'),
    -- Brand
    ('brand.view',         'Lihat brand'),
    ('brand.manage',       'Kelola brand'),
    -- Unit
    ('unit.view',          'Lihat satuan'),
    ('unit.manage',        'Kelola satuan'),
    -- Inventory
    ('inventory.view',     'Lihat stok'),
    ('inventory.adjust',   'Sesuaikan stok'),
    ('inventory.transfer', 'Transfer antar gudang'),
    ('inventory.opname',   'Stock opname'),
    -- Transaction
    ('transaction.view',   'Lihat transaksi'),
    ('transaction.create', 'Buat transaksi'),
    ('transaction.void',   'Void transaksi'),
    ('transaction.refund', 'Refund transaksi'),
    -- Customer
    ('customer.view',      'Lihat pelanggan'),
    ('customer.manage',    'Kelola pelanggan'),
    -- Promotion
    ('promotion.view',     'Lihat promo'),
    ('promotion.manage',   'Kelola promo'),
    -- Supplier & PO
    ('supplier.view',      'Lihat supplier'),
    ('supplier.manage',    'Kelola supplier'),
    ('po.view',            'Lihat PO'),
    ('po.manage',          'Kelola PO'),
    -- Warehouse
    ('warehouse.view',     'Lihat gudang'),
    ('warehouse.manage',   'Kelola gudang'),
    -- Reports
    ('report.sales',       'Laporan penjualan'),
    ('report.inventory',   'Laporan inventaris'),
    ('report.shift',       'Laporan shift'),
    ('report.financial',   'Laporan keuangan'),
    -- Users
    ('user.view',          'Lihat user'),
    ('user.manage',        'Kelola user'),
    -- Shift
    ('shift.manage',       'Kelola shift'),
    -- Fulfillment
    ('fulfillment.view',     'Lihat fulfillment'),
    ('fulfillment.pick',     'Checklist item'),
    ('fulfillment.claim',    'Claim task'),
    ('fulfillment.handover', 'Serah terima'),
    -- Expense
    ('expense.view',       'Lihat pengeluaran'),
    ('expense.manage',     'Kelola pengeluaran'),
    -- Accounting
    ('accounting.view',    'Lihat akuntansi'),
    ('accounting.manage',  'Kelola akuntansi'),
    -- Customer App
    ('customer_app.view',             'Lihat data app pelanggan'),
    ('customer_app.manage_accounts',  'Kelola akun pelanggan'),
    ('customer_app.moderate_reviews', 'Moderasi review'),
    ('customer_app.view_analytics',   'Lihat analytics app');

-- ============================================================
-- 16. ROLE PERMISSIONS
-- ============================================================
-- Owner: semua permission
INSERT INTO role_permissions (role, permission_id)
SELECT 'owner', id FROM permissions;

-- Admin: semua kecuali user.manage
INSERT INTO role_permissions (role, permission_id)
SELECT 'admin', id FROM permissions WHERE code NOT IN ('user.manage');

-- Manager: operasional (tanpa accounting.manage, user.manage)
INSERT INTO role_permissions (role, permission_id)
SELECT 'manager', id FROM permissions WHERE code IN (
    'product.view','product.create','product.update',
    'category.view','category.manage','brand.view','brand.manage',
    'unit.view','inventory.view','inventory.adjust',
    'inventory.transfer','inventory.opname',
    'transaction.view','transaction.create',
    'transaction.void','transaction.refund',
    'customer.view','customer.manage',
    'promotion.view','promotion.manage',
    'supplier.view','supplier.manage','po.view','po.manage',
    'warehouse.view','report.sales','report.inventory',
    'report.shift','report.financial','shift.manage',
    'fulfillment.view','fulfillment.pick','fulfillment.claim','fulfillment.handover',
    'expense.view','expense.manage','accounting.view',
    'customer_app.view','customer_app.moderate_reviews','customer_app.view_analytics'
);

-- Kasir: POS terbatas
INSERT INTO role_permissions (role, permission_id)
SELECT 'kasir', id FROM permissions WHERE code IN (
    'product.view','category.view','brand.view','unit.view',
    'transaction.view','transaction.create',
    'customer.view','customer.manage',
    'shift.manage',
    'fulfillment.view','fulfillment.handover'
);

-- Gudang: inventory & fulfillment
INSERT INTO role_permissions (role, permission_id)
SELECT 'gudang', id FROM permissions WHERE code IN (
    'product.view','category.view','brand.view','unit.view',
    'inventory.view','inventory.adjust','inventory.transfer','inventory.opname',
    'supplier.view','po.view','po.manage','warehouse.view','report.inventory',
    'fulfillment.view','fulfillment.pick','fulfillment.claim'
);
