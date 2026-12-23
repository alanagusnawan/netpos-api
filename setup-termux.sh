#!/data/data/com.termux/files/usr/bin/bash
set -e

# === Modern CLI Styling ===
BOLD="\033[1m"
DIM="\033[2m"
CYAN="\033[36m"
GREEN="\033[32m"
YELLOW="\033[33m"
RESET="\033[0m"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AUTO_YES=false
for arg in "$@"; do
    case "$arg" in
        -y|--yes) AUTO_YES=true ;;
    esac
done

step()    { echo -e "\n${CYAN}${BOLD}[$1]${RESET} ${BOLD}$2${RESET}"; }
success() { echo -e "  ${GREEN}✓${RESET} $1"; }
info()    { echo -e "  ${DIM}➜ $1${RESET}"; }
warn()    { echo -e "  ${YELLOW}⚠${RESET} $1"; }

# Helper Yes/No ringkas: cukup tekan y/n atau Enter untuk default
ask_yn() {
    local prompt="$1"
    local default="${2:-Y}"
    if [ "$AUTO_YES" = true ]; then
        [ "$default" = "Y" ] && return 0 || return 1
    fi
    local hint="[Y/n]"
    [ "$default" = "N" ] && hint="[y/N]"
    read -rn 1 -p "$(echo -e "  ${CYAN}?${RESET} ${prompt} ${DIM}${hint}${RESET} ")" ans
    echo ""
    ans="${ans:-$default}"
    [[ "$ans" =~ ^[Yy]$ ]]
}

echo -e "${CYAN}${BOLD}"
echo "┌──────────────────────────────────────────────────┐"
echo "│       NetPOS • Termux Auto-Setup (Ringkas)       │"
echo "└──────────────────────────────────────────────────┘"
echo -e "${RESET}"
info "Tips: jalankan './setup-termux.sh -y' untuk otomatis Yes semua."

DO_UPGRADE=true
DO_AI_OCR=true
DO_AUTOSTART=true
if [ "$AUTO_YES" = false ]; then
    ask_yn "Update paket Termux?" "Y" || DO_UPGRADE=false
    ask_yn "Pasang dukungan OCR & AI (Tesseract + ONNX)?" "Y" || DO_AI_OCR=false
    ask_yn "Pasang autostart & langsung build kasir-api?" "Y" || DO_AUTOSTART=false
fi

step "1/4" "Menyiapkan Termux & PostgreSQL..."
export DEBIAN_FRONTEND=noninteractive
if [ "$DO_UPGRADE" = true ]; then
    yes "" | pkg update -y
    pkg upgrade -y -o Dpkg::Options::="--force-confdef" -o Dpkg::Options::="--force-confold"
fi
pkg install -y proot-distro git curl wget postgresql
success "Termux, PostgreSQL & paket dasar siap."

# Setup PostgreSQL native di Termux
PGDATA="$PREFIX/var/lib/postgresql"
if [ ! -f "$PGDATA/PG_VERSION" ]; then
    info "Inisialisasi PostgreSQL..."
    mkdir -p "$PGDATA"
    initdb "$PGDATA" >/dev/null
fi
if ! pg_ctl -D "$PGDATA" status >/dev/null 2>&1; then
    pg_ctl -D "$PGDATA" -l "$PGDATA/logfile" start
fi
psql -d postgres -tc "SELECT 1 FROM pg_roles WHERE rolname='mac'" | grep -q 1 || psql -d postgres -c "CREATE USER mac WITH SUPERUSER PASSWORD 'mac';"
psql -d postgres -tc "SELECT 1 FROM pg_database WHERE datname='kasir_pos'" | grep -q 1 || psql -d postgres -c "CREATE DATABASE kasir_pos OWNER mac;"

if [ -d "$SCRIPT_DIR/migrations" ]; then
    info "Menjalankan migrasi database..."
    for f in $(ls "$SCRIPT_DIR"/migrations/*.sql 2>/dev/null | grep -v '\.down\.sql$' | sort); do
        PGPASSWORD=mac psql -U mac -d kasir_pos -q -f "$f" >/dev/null 2>&1 || true
    done
    success "Database kasir_pos & migrasi siap."
fi

step "2/4" "Menyiapkan Ubuntu (proot-distro)..."
if proot-distro login ubuntu -- true >/dev/null 2>&1; then
    info "Ubuntu sudah terpasang, melewati..."
else
    proot-distro install ubuntu
    success "Ubuntu siap."
fi

step "3/4" "Menyiapkan Go & runtime di Ubuntu..."
proot-distro login ubuntu -- bash -c "
set -e
export DEBIAN_FRONTEND=noninteractive
DO_AI_OCR='$DO_AI_OCR'

apt-get update -y
PKGS='curl wget git build-essential ca-certificates'
if [ \"\$DO_AI_OCR\" = 'true' ]; then
    PKGS=\"\$PKGS tesseract-ocr tesseract-ocr-ind tesseract-ocr-eng\"
fi
apt-get install -y -o Dpkg::Options::='--force-confdef' -o Dpkg::Options::='--force-confold' \$PKGS

if ! command -v go >/dev/null 2>&1; then
    echo '  ➜ Mengunduh Go 1.25.0 (linux-arm64)...'
    wget -q https://go.dev/dl/go1.25.0.linux-arm64.tar.gz -O /tmp/go.tar.gz
    rm -rf /usr/local/go
    tar -C /usr/local -xzf /tmp/go.tar.gz
    rm -f /tmp/go.tar.gz
    grep -q '/usr/local/go/bin' /root/.bashrc || echo 'export PATH=\$PATH:/usr/local/go/bin' >> /root/.bashrc
fi
export PATH=\$PATH:/usr/local/go/bin

if [ \"\$DO_AI_OCR\" = 'true' ]; then
    ORT_VERSION='1.32.0'
    if [ ! -f /usr/local/lib/libonnxruntime.so ] || [ \"\$(cat /usr/local/lib/.ort_version 2>/dev/null)\" != \"\$ORT_VERSION\" ]; then
        echo \"  ➜ Mengunduh ONNX Runtime \$ORT_VERSION (linux-aarch64)...\"
        wget -q \"https://github.com/microsoft/onnxruntime/releases/download/v\${ORT_VERSION}/onnxruntime-linux-aarch64-\${ORT_VERSION}.tgz\" -O /tmp/ort.tgz
        tar -xzf /tmp/ort.tgz -C /tmp
        cp /tmp/onnxruntime-linux-aarch64-\${ORT_VERSION}/lib/libonnxruntime.so* /usr/local/lib/
        echo \"\$ORT_VERSION\" > /usr/local/lib/.ort_version
        rm -rf /tmp/ort.tgz /tmp/onnxruntime-linux-aarch64-\${ORT_VERSION}
    fi
    ln -sf /usr/local/lib/libonnxruntime.so /usr/local/lib/onnxruntime.so
    ldconfig
fi
"
success "Environment Ubuntu siap."

# Otomatis siapkan .env & DATABASE_URL
ENV_FILE="$SCRIPT_DIR/.env"
ENV_EXAMPLE="$SCRIPT_DIR/.env.example"
DB_URL="postgres://mac:mac@localhost:5432/kasir_pos?sslmode=disable"
if [ ! -f "$ENV_FILE" ] && [ -f "$ENV_EXAMPLE" ]; then
    cp "$ENV_EXAMPLE" "$ENV_FILE"
fi
if [ -f "$ENV_FILE" ]; then
    if grep -q "^DATABASE_URL=" "$ENV_FILE"; then
        sed -i "s|^DATABASE_URL=.*|DATABASE_URL=$DB_URL|" "$ENV_FILE"
    else
        echo "DATABASE_URL=$DB_URL" >> "$ENV_FILE"
    fi
    success ".env otomatis dikonfigurasi."
fi

step "4/4" "Autostart & Build..."
AUTOSTART_SCRIPT="$SCRIPT_DIR/setup-autostart.sh"
if [ "$DO_AUTOSTART" = true ] && [ -f "$AUTOSTART_SCRIPT" ]; then
    chmod +x "$AUTOSTART_SCRIPT"
    "$AUTOSTART_SCRIPT"
    success "Autostart siap."
    if command -v kasir-build >/dev/null 2>&1; then
        kasir-build || warn "Build awal dilewati, jalankan 'kasir' nanti."
    fi
else
    info "Autostart & build dilewati sesuai pilihan."
fi

echo -e "\n${GREEN}${BOLD}"
echo "┌──────────────────────────────────────────────────┐"
echo "│            ✓ SETUP TERMUX SELESAI!               │"
echo "└──────────────────────────────────────────────────┘"
echo -e "${RESET}"
echo -e "  ${BOLD}Ketik ${CYAN}kasir${RESET}${BOLD} untuk Menu Utama, atau ${CYAN}kasir-up${RESET}${BOLD} untuk langsung jalan.${RESET}\n"
