#!/data/data/com.termux/files/usr/bin/bash
set -e

echo "=== 1. Update Termux & Install proot-distro ==="
pkg update -y && pkg upgrade -y
pkg install -y proot-distro git curl wget

echo "=== 2. Install Ubuntu di dalam Termux ==="
if ! proot-distro list | grep -q "ubuntu.*installed"; then
    proot-distro install ubuntu
else
    echo "Ubuntu sudah terpasang, lanjut..."
fi

echo "=== 3. Setup Environment kasir-api di dalam Ubuntu ==="
proot-distro login ubuntu -- bash -c '
set -e
export DEBIAN_FRONTEND=noninteractive

apt-get update -y
apt-get install -y \
    curl wget git build-essential \
    postgresql postgresql-contrib \
    tesseract-ocr tesseract-ocr-ind tesseract-ocr-eng \
    ca-certificates

# Install Go 1.25 (ARM64) jika belum ada
if ! command -v go >/dev/null 2>&1; then
    echo "Mengunduh Go 1.25.0 (linux-arm64)..."
    wget -q https://go.dev/dl/go1.25.0.linux-arm64.tar.gz -O /tmp/go.tar.gz
    rm -rf /usr/local/go
    tar -C /usr/local -xzf /tmp/go.tar.gz
    rm -f /tmp/go.tar.gz
    echo "export PATH=\$PATH:/usr/local/go/bin" >> /root/.bashrc
fi
export PATH=$PATH:/usr/local/go/bin

# Install ONNX Runtime shared library (ARM64) untuk onnxruntime_go
ORT_VERSION="1.20.1"
if [ ! -f /usr/local/lib/libonnxruntime.so ]; then
    echo "Mengunduh ONNX Runtime $ORT_VERSION (linux-aarch64)..."
    wget -q "https://github.com/microsoft/onnxruntime/releases/download/v${ORT_VERSION}/onnxruntime-linux-aarch64-${ORT_VERSION}.tgz" -O /tmp/ort.tgz
    tar -xzf /tmp/ort.tgz -C /tmp
    cp /tmp/onnxruntime-linux-aarch64-${ORT_VERSION}/lib/libonnxruntime.so* /usr/local/lib/
    ldconfig
    rm -rf /tmp/ort.tgz /tmp/onnxruntime-linux-aarch64-${ORT_VERSION}
fi

# ================================================================
# POSTGRESQL: (1) chown root:root  (2) freeze shared buffer
# ================================================================
PG_VERSION=$(ls /etc/postgresql/ | sort -V | tail -n1)
PG_CONF="/etc/postgresql/${PG_VERSION}/main/postgresql.conf"
PG_HBA="/etc/postgresql/${PG_VERSION}/main/pg_hba.conf"
PG_DATA="/var/lib/postgresql/${PG_VERSION}/main"

# --- Stop dulu service lama sebelum chown ---
service postgresql stop 2>/dev/null || true
pg_ctlcluster "${PG_VERSION}" main stop 2>/dev/null || true

# --- (1) Ubah ownership: postgres:postgres -> root:root ---
echo ">>> [PG] chown -R root:root semua path PostgreSQL"
chown -R root:root /var/lib/postgresql
mkdir -p /var/run/postgresql /var/log/postgresql
chown -R root:root /var/run/postgresql
chown -R root:root /var/log/postgresql
chown -R root:root /etc/postgresql

# --- (2) Freeze shared buffer ---
echo ">>> [PG] Freeze shared buffer: dynamic_shared_memory_type=none, shared_buffers=64MB"
sed -i -E "s|^[#[:space:]]*dynamic_shared_memory_type[[:space:]]*=.*|dynamic_shared_memory_type = none|" "$PG_CONF"
sed -i -E "s|^[#[:space:]]*shared_buffers[[:space:]]*=.*|shared_buffers = 64MB|" "$PG_CONF"
sed -i -E "s|^[#[:space:]]*unix_socket_directories[[:space:]]*=.*|unix_socket_directories = '\''/var/run/postgresql'\''|" "$PG_CONF"
sed -i -E "s|^[#[:space:]]*listen_addresses[[:space:]]*=.*|listen_addresses = '\''localhost'\''|" "$PG_CONF"
grep -q "^dynamic_shared_memory_type" "$PG_CONF" || echo "dynamic_shared_memory_type = none" >> "$PG_CONF"
grep -q "^shared_buffers"            "$PG_CONF" || echo "shared_buffers = 64MB"                >> "$PG_CONF"
grep -q "^unix_socket_directories"   "$PG_CONF" || echo "unix_socket_directories = '\''/var/run/postgresql'\''" >> "$PG_CONF"
grep -q "^listen_addresses"          "$PG_CONF" || echo "listen_addresses = '\''localhost'\''"  >> "$PG_CONF"

# --- (3) pg_hba.conf: pakai trust (karena peer auth butuh OS user = postgres) ---
cat > "$PG_HBA" << '\''HBAEOF'\''
# Modified by setup script: trust for local connections (proot root mode)
local   all             all                                     trust
host    all             all             127.0.0.1/32            trust
host    all             all             ::1/128                 trust
HBAEOF
chown root:root "$PG_HBA"

# --- (4) Workaround root-check: LD_PRELOAD bypass geteuid()/getuid() ---
cat > /usr/local/lib/nonroot.c << '\''CEOF'\''
#include <sys/types.h>
uid_t geteuid(void) { return 1000; }
uid_t getuid(void)  { return 1000; }
CEOF
gcc -shared -fPIC -O2 -o /usr/local/lib/nonroot.so /usr/local/lib/nonroot.c
chmod 755 /usr/local/lib/nonroot.so

# --- (5) Wrapper start-pg (pengganti service postgresql start) ---
cat > /usr/local/bin/start-pg << '\''STARTEOF'\''
#!/bin/bash
set -e
PG_VERSION=$(ls /etc/postgresql/ | sort -V | tail -n1)
PG_CONF="/etc/postgresql/${PG_VERSION}/main/postgresql.conf"
PG_DATA="/var/lib/postgresql/${PG_VERSION}/main"
LD_PRELOAD=/usr/local/lib/nonroot.so \
    /usr/lib/postgresql/${PG_VERSION}/bin/pg_ctl \
    -D "${PG_DATA}" -o "-c config_file=${PG_CONF}" \
    -l /var/log/postgresql/postgresql.log -w start
STARTEOF
chmod +x /usr/local/bin/start-pg

# --- (6) Start PostgreSQL (via wrapper, LD_PRELOAD) ---
echo ">>> [PG] Start PostgreSQL..."
/usr/local/bin/start-pg

# --- (7) Buat role mac & database kasir_pos ---
echo ">>> [PG] Buat role mac & database kasir_pos"
psql -U postgres -h /var/run/postgresql -tc \
    "SELECT 1 FROM pg_roles WHERE rolname='\''mac'\''" | grep -q 1 \
    || psql -U postgres -h /var/run/postgresql \
       -c "CREATE USER mac WITH SUPERUSER PASSWORD '\''mac'\'';"

psql -U postgres -h /var/run/postgresql -tc \
    "SELECT 1 FROM pg_database WHERE datname='\''kasir_pos'\''" | grep -q 1 \
    || psql -U postgres -h /var/run/postgresql \
       -c "CREATE DATABASE kasir_pos OWNER mac;"

echo "=== Setup Ubuntu selesai! ==="
'

echo ""
echo "===================================================="
echo "SETUP TERMUX SELESAI!"
echo "Langkah menjalankan kasir-api:"
echo "1. Masuk ke Ubuntu:  proot-distro login ubuntu"
echo "2. Jalankan PostgreSQL:  start-pg"
echo "   (JANGAN pakai 'service postgresql start' — ownership root:root"
echo "    dan postgres menolak jalan sebagai root tanpa LD_PRELOAD)"
echo "3. Masuk ke folder kasir-api Anda, lalu jalankan:"
echo "   go run ./cmd/..."
echo "===================================================="