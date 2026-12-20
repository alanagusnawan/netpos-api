# KASIR POS API (`kasir-api`)

Backend API untuk sistem **KASIR POS** (Minimarket, Grosir, dan Hybrid) berbasis **Go Fiber**, **PostgreSQL 15 + pgvector**, **ONNX Runtime (MobileNetV3)** untuk image scan produk, dan **Tesseract OCR** untuk scan struk pengeluaran + auto-update stok.

---

## 1. Fitur Utama

- **POS & Transaksi**: Checkout atomic (`FOR UPDATE`), Hold/Recall transaksi, Void, Shift kasir (Open/Close), Pembayaran Cash/QRIS/Debit/Credit/E-Wallet/Tempo.
- **Katalog & Master Data**: Products (lengkap dengan multi-barcode, foto, stok awal), Categories, Brands, Units, Attributes, Variants, Bundles, Price Lists.
- **Inventaris & Purchasing**: Multi-warehouse, Stock Adjustment, Low Stock Alerts, Stock Transfer antar gudang, Stock Opname, Purchase Order & Goods Receipt, Stock Movements, Returns.
- **Wholesale (Grosir/Hybrid)**: Sales Documents (Quotation/Sales Order), Fulfillment (Pick & Handover), Accounts Receivable (Piutang Tempo & Pembayaran), Delivery Routes.
- **Akuntansi & Laporan**: Chart of Accounts (COA), Journal Entries, Expenses, Daily Sales, Trial Balance, Profit & Loss, Balance Sheet, Fixed Assets, Bank Accounts, Daily Closings.
- **AI & OCR**:
  - **ONNX Image Scan** (`POST /api/products/scan-image`): Ekstrak embedding gambar produk via MobileNetV3.
  - **OCR Struk Pengeluaran** (`POST /api/expenses/ocr` -> review/revisi -> `POST /api/expenses/confirm`): Scan foto struk belanja, ekstrak daftar barang & harga beli, lalu simpan ke pengeluaran sekaligus menambah stok barang.
- **Integrasi & Otomasi**: WhatsApp Receipt deep link (`wa.me`), Background Job Worker, Cron Scheduler (`release_expired_cart_reservations`), Rate Limiting, Audit Log, dan Swagger UI.

---

## 2. Struktur Folder

```text
kasir-api/
├── cmd/
│   ├── api/main.go          # Entrypoint server API
│   └── tray/main.go         # Entrypoint System Tray (Desktop)
├── internal/
│   ├── ai/                  # ONNX MobileNetV3 image scanner
│   ├── config/              # Load .env configuration
│   ├── cron/                # Background scheduler
│   ├── db/                  # PostgreSQL pgxpool & RLS
│   ├── handler/             # HTTP handlers (221+ routes)
│   ├── middleware/          # Auth, RBAC, Store Mode, RateLimit, AuditLog
│   ├── model/               # DTO & request/response structs
│   ├── ocr/                 # Tesseract OCR receipt parser
│   ├── repository/          # Database queries & atomic transactions
│   └── worker/              # Background job worker
├── migrations/              # 45 file migrasi SQL (.up.sql)
├── models/                  # Model ONNX (mobilenetv3.onnx)
├── docs/                    # Generated Swagger (docs.go, swagger.json, swagger.yaml)
├── installer/
│   ├── build-all.sh         # Build binary & paket release/
│   ├── install.sh           # One-click installer macOS & Linux
│   └── install.ps1          # One-click installer Windows
├── .env                     # Konfigurasi environment
└── Makefile
```

---

## 3. Setup Development (Lokal)

### Prasyarat

- **Go 1.22+**
- **PostgreSQL 15** + ekstensi **pgvector**
- **ONNX Runtime** (`brew install onnxruntime` di macOS)
- **Tesseract OCR** (`brew install tesseract` di macOS)

### Langkah Setup

1. **Siapkan Database**:
   ```bash
   createdb kasir_pos
   psql -d kasir_pos -c "CREATE EXTENSION IF NOT EXISTS vector;"
   for f in migrations/*.up.sql; do psql -d kasir_pos -f "$f"; done
   ```
2. **Konfigurasi `.env`**:
   Salin `.env.example` ke `.env` dan sesuaikan `DB_*`, `APP_PORT`, `ONNX_ENABLED=true`.
3. **Generate Swagger & Jalankan Server**:
   ```bash
   swag init -g cmd/api/main.go -o docs
   go build -o bin/kasir-api ./cmd/api
   ./bin/kasir-api
   ```
4. **Akses**:
   - Healthcheck: `http://localhost:8080/health`
   - Swagger UI: `http://localhost:8080/swagger/index.html`

---

## 4. Cara Buat Paket Release (Tanpa Source Code)

Untuk membuat paket siap distribusi di folder `release/` (hanya berisi `bin/`, `models/`, `migrations/`, `.env`, dan `installer/`):

```bash
cd /Users/mac/NetPOS/kasir-api
./installer/build-all.sh
```

Hasil paket akan tersedia di `release/kasirpos-<os>-<arch>/`.

> **Catatan**: Karena `onnxruntime_go` menggunakan CGO, jalankan `build-all.sh` di masing-masing OS target (macOS, Linux, atau Windows) untuk menghasilkan binary native.

---

## 5. Cara Install (One-Click Installer)

Copy folder `release/kasirpos-.../` ke komputer tujuan, lalu jalankan sesuai kebutuhan:

### A. Komputer Biasa / Kasir (Dengan System Tray)

Otomatis install dependencies, setup DB, copy hasil build ke `~/KasirPOS` (atau `C:\KasirPOS` di Windows), dan **auto-start saat komputer nyala** dengan ikon **System Tray** (menu: _Status_, _Edit Config (.env)_, _Open Log_, _Restart Server_, _Exit_).

- **macOS / Linux**:
  ```bash
  ./installer/install.sh
  ```
- **Windows (PowerShell)**:
  ```powershell
  .\installer\install.ps1
  ```

### B. Komputer Server (Tanpa System Tray)

Langsung berjalan sebagai background service (`launchd` di macOS, `systemd` di Linux, `Scheduled Task` di Windows) dan otomatis menyala saat server booting.

- **macOS / Linux**:
  ```bash
  ./installer/install.sh --server
  ```
- **Windows (PowerShell as Administrator)**:
  ```powershell
  .\installer\install.ps1 -Server
  ```


---

## Menjalankan di Android (Termux + Ubuntu) — Panduan dari Awal

Panduan lengkap menjalankan `kasir-api` (Go, PostgreSQL, Tesseract OCR, dan ONNX Runtime) di HP Android mulai dari Termux baru terinstal.

### 1. Persiapan Awal di Termux
1. Install **Termux** (disarankan dari **F-Droid** atau GitHub Releases resmi, bukan Play Store).
2. Buka Termux, lalu berikan izin akses penyimpanan HP:
   ```bash
   termux-setup-storage
   ```
   *(Tekan **Allow / Izinkan** jika muncul pop-up izin).*
3. Update paket bawaan Termux dan install `git`:
   ```bash
   pkg update -y && pkg upgrade -y
   pkg install -y git
   ```

### 2. Salin / Clone Proyek `kasir-api`
- **Jika pakai Git:**
  ```bash
  git clone https://github.com/alanagusnawan/netpos-api.git kasir-api
  cd kasir-api
  ```
- **Jika menyalin folder dari PC ke penyimpanan HP (misal ke folder `Download/kasir-api`):**
  ```bash
  cp -r ~/storage/downloads/kasir-api ~/kasir-api
  cd ~/kasir-api
  ```

### 3. Jalankan Skrip Setup Otomatis
```bash
chmod +x setup-termux.sh
./setup-termux.sh
```
Skrip ini akan otomatis menginstal:
- `proot-distro` + Ubuntu
- Go 1.25.0 (`linux-arm64`)
- PostgreSQL (beserta user `mac` dan database `kasir_pos`)
- Tesseract OCR (`tesseract-ocr`, `tesseract-ocr-ind`, `tesseract-ocr-eng`)
- ONNX Runtime (`libonnxruntime.so` untuk `linux-aarch64`)

### 4. Konfigurasi `.env`
Masuk ke Ubuntu, lalu pastikan file `.env` sudah ada dan sesuai:
```bash
proot-distro login ubuntu
cd ~/kasir-api
cp -n .env.example .env
```
Pastikan `DATABASE_URL` di `.env` mengarah ke database lokal:
```env
DATABASE_URL=postgres://mac:mac@localhost:5432/kasir_pos?sslmode=disable
```

### 5. Menjalankan Server `kasir-api`
Setiap kali ingin menjalankan server di Termux:
```bash
proot-distro login ubuntu
service postgresql start
cd ~/kasir-api
go run ./cmd/api
```

Server akan berjalan di port `8080` (bisa diakses dari HP itu sendiri di `http://localhost:8080` atau dari perangkat lain di Wi-Fi yang sama menggunakan IP lokal HP).
