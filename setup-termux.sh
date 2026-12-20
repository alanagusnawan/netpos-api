#!/data/data/com.termux/files/usr/bin/bash
set -e

# === Modern CLI Styling ===
BOLD="\033[1m"
DIM="\033[2m"
CYAN="\033[36m"
GREEN="\033[32m"
YELLOW="\033[33m"
RED="\033[31m"
RESET="\033[0m"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

step()    { echo -e "\n${CYAN}${BOLD}[$1]${RESET} ${BOLD}$2${RESET}"; }
success() { echo -e "  ${GREEN}✓${RESET} $1"; }
info()    { echo -e "  ${DIM}➜ $1${RESET}"; }
warn()    { echo -e "  ${YELLOW}⚠${RESET} $1"; }

echo -e "${CYAN}${BOLD}"
echo "┌──────────────────────────────────────────────────┐"
echo "│       NetPOS • Termux Auto-Setup (Android)       │"
echo "└──────────────────────────────────────────────────┘"
echo -e "${RESET}"

step "1/4" "Memperbarui Termux & memasang paket dasar + PostgreSQL..."
pkg update -y && pkg upgrade -y
pkg install -y proot-distro git curl wget postgresql
success "Termux, PostgreSQL & paket dasar siap."

# Setup PostgreSQL native di Termux (menghindari bug ownership proot)
PGDATA="$PREFIX/var/lib/postgresql"
if [ ! -f "$PGDATA/PG_VERSION" ]; then
    info "Menginisialisasi database PostgreSQL di Termux..."
    mkdir -p "$PGDATA"
    initdb "$PGDATA" >/dev/null
fi
if ! pg_ctl -D "$PGDATA" status >/dev/null 2>&1; then
    pg_ctl -D "$PGDATA" -l "$PGDATA/logfile" start
fi
psql -d postgres -tc "SELECT 1 FROM pg_roles WHERE rolname='mac'" | grep -q 1 || psql -d postgres -c "CREATE USER mac WITH SUPERUSER PASSWORD 'mac';"
psql -d postgres -tc "SELECT 1 FROM pg_database WHERE datname='kasir_pos'" | grep -q 1 || psql -d postgres -c "CREATE DATABASE kasir_pos OWNER mac;"
success "PostgreSQL berjalan & database kasir_pos siap."

# Otomatis jalankan migrasi SQL ke database kasir_pos
if [ -d "$SCRIPT_DIR/migrations" ]; then
    info "Menjalankan migrasi database..."
    for f in $(ls "$SCRIPT_DIR"/migrations/*.sql 2>/dev/null | grep -v '\.down\.sql$' | sort); do
        PGPASSWORD=mac psql -U mac -d kasir_pos -q -f "$f" >/dev/null 2>&1 || true
    done
    success "Migrasi database selesai."
fi

step "2/4" "Memasang Ubuntu melalui proot-distro..."
if proot-distro login ubuntu -- true >/dev/null 2>&1; then
    info "Ubuntu sudah terpasang, melewati..."
else
    proot-distro install ubuntu || true
    success "Ubuntu siap."
fi

step "3/4" "Menyiapkan Go, PostgreSQL, Tesseract & ONNX di Ubuntu..."
proot-distro login ubuntu -- bash -c '
set -e
export DEBIAN_FRONTEND=noninteractive

apt-get update -y
apt-get install -y \
    curl wget git build-essential \
    tesseract-ocr tesseract-ocr-ind tesseract-ocr-eng \
    ca-certificates

# Install Go 1.25 (ARM64) jika belum ada
if ! command -v go >/dev/null 2>&1; then
    echo "  ➜ Mengunduh Go 1.25.0 (linux-arm64)..."
    wget -q https://go.dev/dl/go1.25.0.linux-arm64.tar.gz -O /tmp/go.tar.gz
    rm -rf /usr/local/go
    tar -C /usr/local -xzf /tmp/go.tar.gz
    rm -f /tmp/go.tar.gz
    echo "export PATH=\$PATH:/usr/local/go/bin" >> /root/.bashrc
fi
export PATH=$PATH:/usr/local/go/bin

# Install ONNX Runtime shared library (ARM64) untuk onnxruntime_go
ORT_VERSION="1.24.2"
if [ ! -f /usr/local/lib/libonnxruntime.so ] || [ "$(cat /usr/local/lib/.ort_version 2>/dev/null)" != "$ORT_VERSION" ]; then
    echo "  ➜ Mengunduh ONNX Runtime $ORT_VERSION (linux-aarch64)..."
    wget -q "https://github.com/microsoft/onnxruntime/releases/download/v${ORT_VERSION}/onnxruntime-linux-aarch64-${ORT_VERSION}.tgz" -O /tmp/ort.tgz
    tar -xzf /tmp/ort.tgz -C /tmp
    cp /tmp/onnxruntime-linux-aarch64-${ORT_VERSION}/lib/libonnxruntime.so* /usr/local/lib/
    echo "$ORT_VERSION" > /usr/local/lib/.ort_version
    rm -rf /tmp/ort.tgz /tmp/onnxruntime-linux-aarch64-${ORT_VERSION}
fi
ln -sf /usr/local/lib/libonnxruntime.so /usr/local/lib/onnxruntime.so
ldconfig

'
success "Environment Ubuntu (Go, Tesseract, ONNX) siap."

# Otomatis siapkan .env & DATABASE_URL
ENV_FILE="$SCRIPT_DIR/.env"
ENV_EXAMPLE="$SCRIPT_DIR/.env.example"
DB_URL="postgres://mac:mac@localhost:5432/kasir_pos?sslmode=disable"
if [ ! -f "$ENV_FILE" ] && [ -f "$ENV_EXAMPLE" ]; then
    cp "$ENV_EXAMPLE" "$ENV_FILE"
    info "Menyalin .env.example menjadi .env"
fi
if [ -f "$ENV_FILE" ]; then
    if grep -q "^DATABASE_URL=" "$ENV_FILE"; then
        sed -i "s|^DATABASE_URL=.*|DATABASE_URL=$DB_URL|" "$ENV_FILE"
    else
        echo "DATABASE_URL=$DB_URL" >> "$ENV_FILE"
    fi
    success "DATABASE_URL di .env otomatis disesuaikan."
fi

step "4/4" "Menjalankan setup-autostart.sh..."
AUTOSTART_SCRIPT="$SCRIPT_DIR/setup-autostart.sh"
if [ -f "$AUTOSTART_SCRIPT" ]; then
    chmod +x "$AUTOSTART_SCRIPT"
    "$AUTOSTART_SCRIPT"
    success "setup-autostart.sh selesai dijalankan."
    info "Menjalankan build awal binary kasir-api..."
    kasir-build || warn "Build awal dilewati, bisa dijalankan nanti lewat menu 'kasir'."
else
    warn "File $AUTOSTART_SCRIPT tidak ditemukan, melewati autostart."
fi

echo -e "\n${GREEN}${BOLD}"
echo "┌──────────────────────────────────────────────────┐"
echo "│            ✓ SETUP TERMUX SELESAI!               │"
echo "└──────────────────────────────────────────────────┘"
echo -e "${RESET}"
echo -e "  ${BOLD}Ketik ${CYAN}kasir${RESET}${BOLD} untuk membuka Menu Utama.${RESET}"
echo -e "  ${DIM}(Atau langsung jalankan: kasir-up)${RESET}\n"
