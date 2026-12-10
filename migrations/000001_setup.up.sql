-- ============================================================
-- EXTENSIONS
-- ============================================================
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- ============================================================
-- ENUMS
-- ============================================================
CREATE TYPE user_role AS ENUM ('owner','admin','manager','kasir','gudang');
CREATE TYPE product_unit AS ENUM ('pcs','kg','gram','liter','ml','pack','box','lusin');
CREATE TYPE stock_move_type AS ENUM (
    'purchase_in','sale_out','return_in','return_out',
    'adjustment','opname','damage','expired','lost',
    'reserve','release','transfer_in','transfer_out','repack_in','repack_out'
);
CREATE TYPE po_status AS ENUM ('draft','ordered','partial_received','received','cancelled');
CREATE TYPE payment_status AS ENUM ('unpaid','partial','paid','refunded');
CREATE TYPE payment_method AS ENUM (
    'cash','qris','debit','credit','ewallet','transfer','store_credit','gift_card','member_points'
);
CREATE TYPE transaction_status AS ENUM ('draft','held','completed','cancelled','refunded');
CREATE TYPE shift_status AS ENUM ('open','closed');
CREATE TYPE discount_type AS ENUM ('percentage','fixed_amount','buy_x_get_y');
CREATE TYPE customer_tier AS ENUM ('bronze','silver','gold','platinum');
CREATE TYPE return_type AS ENUM ('refund','exchange','store_credit');
CREATE TYPE return_source AS ENUM ('customer','supplier');
CREATE TYPE store_mode AS ENUM ('minimarket','grosir','hybrid');
CREATE TYPE sales_doc_type AS ENUM ('quotation','sales_order');
CREATE TYPE sales_doc_status AS ENUM (
    'draft','sent','approved','partial','completed','cancelled','expired'
);

-- ============================================================
-- HELPER FUNCTION: set_updated_at
-- ============================================================
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
