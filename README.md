# NetPOS API (`kasir-api`)

Backend REST API untuk sistem **NetPOS** (Minimarket, Grosir, dan Hybrid) berbasis **Go 1.25 (Fiber)**, **PostgreSQL 15 + pgvector**, **ONNX Runtime (MobileNetV3)** untuk pengenalan gambar produk, dan **Tesseract OCR** untuk ekstraksi struk pengeluaran.

---

## Ringkasan Arsitektur & Modul

| Modul | Kemampuan Utama |
|---|---|
| **POS & Shift** | Checkout atomic (`FOR UPDATE`), Hold/Recall, Void, Retur, Buka/Tutup Shift & mutasi kas (`shift_cash_movements`), Multi-metode bayar (`cash`, `qris`, `debit`, `credit`, `ewallet`, `transfer`, `tempo`) |
| **Katalog & Label Harga** | Produk (multi-barcode, foto, varian, bundle, price list), Kategori, Brand, Satuan, Atribut, antrean cetak label otomatis (`/api/products/labels/queue`, `/api/products/labels/mark-printed`) dengan trigger perubahan harga |
| **Inventaris & Purchasing** | Multi-gudang, Penyesuaian Stok (`allow_negative_stock` configurable), Low Stock Alert, Transfer antar gudang, Purchase Order (termasuk auto-PO dari low stock & partial receive), Opname, Supplier & AP |
| **Wholesale (Grosir/Hybrid)** | Sales Document (Quotation / Sales Order), Fulfillment (Pick & Handover), Piutang Tempo (`/api/ar`), Delivery Routes |
| **Akuntansi & Laporan** | COA, Jurnal otomatis, Pengeluaran + OCR Struk, Daily Sales, Trial Balance, Profit & Loss, Balance Sheet, AR/AP Aging, Fixed Assets, Bank Accounts, Daily Closing |
| **Pengguna, Sistem, & RBAC** | CRUD User (`bcrypt` password, PIN kasir, role `owner/admin/manager/kasir/gudang`), RBAC permission matrix, Store/Warehouse, Settings (`jsonb`), Backup/Restore SQL, Feature Flags, Audit Log, Cron & Background Job Worker |
| **AI & OCR** | Embedding gambar produk `vector(512)` via MobileNetV3 (`POST /api/products/scan-image`) & parser struk belanja via Tesseract OCR (`POST /api/expenses/ocr` -> `/confirm`) |

---

## Struktur Proyek

```text
kasir-api/
├── cmd/
│   ├── api/main.go          # Entrypoint HTTP server & route registration
│   └── tray/main.go         # Entrypoint System Tray (Desktop)
├── internal/
│   ├── ai/                  # ONNX MobileNetV3 image scanner
│   ├── config/              # Loader konfigurasi .env
│   ├── cron/                # Scheduler (reservasi cart, notifikasi low stock)
│   ├── db/                  # pgxpool & PostgreSQL RLS helper
│   ├── handler/             # HTTP handlers
│   ├── middleware/          # Firebase Auth / Dev Bypass, RBAC, Store Mode, RateLimit, AuditLog
│   ├── model/               # DTO & request/response structs
│   ├── ocr/                 # Tesseract OCR receipt parser
│   ├── repository/          # Query & transaksi database
│   └── worker/              # Background job worker (job_queue)
├── migrations/              # 54 file migrasi SQL (.up.sql)
├── models/                  # Model ONNX (mobilenetv3.onnx)
├── docs/                    # Generated Swagger (docs.go, swagger.json, swagger.yaml)
├── installer/               # build-all.sh, install.sh, install.ps1
├── setup-termux.sh          # Auto-setup Termux (Android) mode [Y/n] atau -y
├── setup-autostart.sh       # Menu CLI 'kasir' & autostart di Termux
└── Makefile
```

---

## Development Lokal

### Prasyarat

- **Go 1.25+**
- **PostgreSQL 15+** dengan ekstensi **`pgvector`**
- **ONNX Runtime** (`brew install onnxruntime` di macOS) — opsional jika `ONNX_ENABLED=false`
- **Tesseract OCR** (`brew install tesseract` di macOS)

### Menjalankan

1. **Siapkan database & migrasi**:
   ```bash
   createdb kasir_pos
   psql -d kasir_pos -c "CREATE EXTENSION IF NOT EXISTS vector;"
   make migrate-up
   ```
2. **Konfigurasi `.env`**:
   ```bash
   cp -n .env.example .env
   ```
   Sesuaikan `DATABASE_URL` (atau `DB_*`), `APP_PORT`, dan `FIREBASE_ENABLED`.
3. **Build & jalankan server**:
   ```bash
   make build
   ./bin/kasir-api
   ```
   *(Opsional untuk regenerate Swagger: `swag init -g cmd/api/main.go -o docs`)*

- **Healthcheck**: `http://localhost:8080/health`
- **Swagger UI**: `http://localhost:8080/swagger/index.html`

---

## Menjalankan di Android (Termux + Ubuntu)

1. Pasang **Termux** (disarankan dari **F-Droid** atau GitHub Releases) dan izinkan penyimpanan:
   ```bash
   termux-setup-storage
   ```
2. Salin atau clone repo `kasir-api`, lalu jalankan setup otomatis:
   ```bash
   cd ~/kasir-api
   chmod +x setup-termux.sh

   # Mode interaktif ringkas (cukup tekan y / n / Enter)
   ./setup-termux.sh

   # Atau mode otomatis penuh tanpa pertanyaan
   ./setup-termux.sh -y
   ```
   Skrip otomatis menyiapkan PostgreSQL native Termux (`kasir_pos` + migrasi), `proot-distro` Ubuntu, Go 1.25 (`linux-arm64`), Tesseract OCR, ONNX Runtime (`linux-aarch64`), `.env`, dan autostart.
3. Setelah selesai, gunakan perintah singkat:
   - `kasir` — membuka menu utama manajemen server
   - `kasir-up` — langsung menyalakan server di port `8080`

---

## Paket Release & Installer (Desktop / Server)

Buat paket distribusi di `release/` (berisi `bin/`, `models/`, `migrations/`, `.env`, dan `installer/`):

```bash
./installer/build-all.sh
```

> Karena `onnxruntime_go` memakai CGO, jalankan `build-all.sh` di masing-masing OS target (`macOS`, `Linux`, atau `Windows`).

### Install di Mesin Tujuan

- **Komputer Kasir (dengan System Tray & autostart)**:
  - macOS / Linux: `./installer/install.sh`
  - Windows (PowerShell): `.\installer\install.ps1`
- **Server (background service tanpa tray)**:
  - macOS / Linux: `./installer/install.sh --server`
  - Windows (PowerShell Administrator): `.\installer\install.ps1 -Server`

---

## Verifikasi Backend

```bash
go vet ./...
go test -count=1 ./internal/...
go build -o ./bin/kasir-api ./cmd/api
```
