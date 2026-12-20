#!/data/data/com.termux/files/usr/bin/bash
# ====================================================================
# Setup kasir-api di HP  -- v9
#
# PERUBAHAN BESAR di v9:
#   PostgreSQL TIDAK lagi dipasang di dalam proot Ubuntu. initdb di proot
#   macet berulang kali di "performing post-bootstrap initialization"
#   (v4, v7, v8: tahap yang sama). Sekarang PostgreSQL dipasang NATIVE di
#   Termux (paket resmi Termux): tanpa proot, tanpa LD_PRELOAD palsu,
#   tanpa wrapper initdb. Termux & proot berbagi jaringan, jadi kasir-api
#   di Ubuntu tetap terhubung lewat 127.0.0.1:5432.
#
#   Pembagian tugas:
#     Termux        : PostgreSQL (start-pg / stop-pg / status-pg)
#     proot Ubuntu  : Go 1.25, ONNX Runtime, Tesseract (jalankan kasir-api)
#
#   Koneksi untuk kasir-api:
#     postgres://mac:mac@127.0.0.1:5432/kasir_pos?sslmode=disable
#
# Tetap dari versi sebelumnya:
#   - Penanda .kasir_initdb_ok: cluster setengah jadi dibuat ulang
#   - Laporan heartbeat saat initdb, log di $PREFIX/tmp/initdb.log
#
# Pemakaian:
#   bash setup-kasir.sh
# ====================================================================
set -e

echo "=== 1. Update Termux & Install paket ==="
pkg update -y && pkg upgrade -y
pkg install -y proot-distro git curl wget postgresql

echo "=== 2. PostgreSQL native di Termux ==="
PGDATA="$PREFIX/var/lib/postgresql"
PGLOG="$PREFIX/var/log/postgresql.log"
INITDB_LOG="$PREFIX/tmp/initdb.log"
INITDB_OK="${PGDATA}/.kasir_initdb_ok"
mkdir -p "$PREFIX/var/log" "$PREFIX/tmp" "$PREFIX/var/lib"

# --- (a) Buat cluster kalau belum ada / belum selesai ---
if [ -f "${INITDB_OK}" ] && [ -f "${PGDATA}/PG_VERSION" ]; then
    echo ">>> [PG] Cluster sudah ada & utuh, dipakai ulang"
else
    if [ -d "${PGDATA}" ] && [ -n "$(ls -A "${PGDATA}" 2>/dev/null)" ]; then
        echo ">>> [PG] Cluster lama tidak lengkap -> dibuat ulang"
    else
        echo ">>> [PG] Cluster belum ada -> buat baru dengan initdb"
    fi
    pkill -9 -x postgres 2>/dev/null || true
    pkill -9 -x initdb 2>/dev/null || true
    sleep 1
    rm -rf "${PGDATA}"
    mkdir -p "${PGDATA}"
    chmod 700 "${PGDATA}"

    echo ">>> [PG] Ruang disk kosong: $(df -h "$PREFIX" 2>/dev/null | awk 'NR==2{print $4}')"
    echo ">>> [PG] Menjalankan initdb (JANGAN dihentikan). Log: ${INITDB_LOG}"
    : > "${INITDB_LOG}"
    timeout 900 initdb -D "${PGDATA}" -U postgres -A trust -E UTF8 \
        --locale=C --no-sync < /dev/null > "${INITDB_LOG}" 2>&1 &
    IPID=$!

    START_TS=$(date +%s)
    TICK=0
    while kill -0 "${IPID}" 2>/dev/null; do
        sleep 5
        TICK=$((TICK + 1))
        if [ $((TICK % 2)) -eq 0 ] && kill -0 "${IPID}" 2>/dev/null; then
            NOW=$(date +%s)
            ELAPSED=$((NOW - START_TS))
            LAST=$(tail -n 1 "${INITDB_LOG}" 2>/dev/null | cut -c1-50)
            SIZE=$(du -sk "${PGDATA}" 2>/dev/null | cut -f1)
            echo "    ... ${ELAPSED}s | data: ${SIZE:-0} KB | log: ${LAST:-kosong}"
        fi
    done

    IRC=0
    wait "${IPID}" || IRC=$?
    if [ "${IRC}" = "0" ]; then
        echo ">>> [PG] initdb selesai ✓"
        tail -n 4 "${INITDB_LOG}"
        touch "${INITDB_OK}"
    else
        echo "!!! [PG] initdb GAGAL. Kode keluar: ${IRC} (124 = kena timeout 900 detik)"
        echo "--- 40 baris terakhir ${INITDB_LOG} ---"
        tail -n 40 "${INITDB_LOG}"
        rm -rf "${PGDATA}"
        exit 1
    fi
fi

# --- (b) Config: override di akhir postgresql.conf ---
CONF="${PGDATA}/postgresql.conf"
sed -i '/^# >>> KASIR-OVERRIDE BEGIN/,/^# <<< KASIR-OVERRIDE END/d' "${CONF}"
cat >> "${CONF}" << CONFEOF
# >>> KASIR-OVERRIDE BEGIN (dibuat otomatis oleh skrip setup, jangan diedit)
listen_addresses = 'localhost'
unix_socket_directories = '${PREFIX}/tmp'
shared_buffers = 32MB
max_connections = 20
# <<< KASIR-OVERRIDE END
CONFEOF

# --- (c) Wrapper start-pg / stop-pg / status-pg (di Termux) ---
cat > "$PREFIX/bin/start-pg" << STARTEOF
#!/data/data/com.termux/files/usr/bin/bash
if pg_isready -h 127.0.0.1 -q; then
    echo "PostgreSQL sudah berjalan"
    exit 0
fi
# Tidak merespons: buang sisa proses & file basi
pkill -9 -x postgres 2>/dev/null || true
sleep 1
rm -f "${PGDATA}/postmaster.pid" "${PREFIX}"/tmp/.s.PGSQL.5432*
exec pg_ctl -D "${PGDATA}" -l "${PGLOG}" -w -t 60 start
STARTEOF
chmod +x "$PREFIX/bin/start-pg"

cat > "$PREFIX/bin/stop-pg" << STOPEOF
#!/data/data/com.termux/files/usr/bin/bash
if ! pg_isready -h 127.0.0.1 -q; then
    echo "PostgreSQL memang tidak berjalan"
    rm -f "${PGDATA}/postmaster.pid" "${PREFIX}"/tmp/.s.PGSQL.5432*
    exit 0
fi
exec pg_ctl -D "${PGDATA}" -w -t 30 stop -m fast
STOPEOF
chmod +x "$PREFIX/bin/stop-pg"

cat > "$PREFIX/bin/status-pg" << STATEOF
#!/data/data/com.termux/files/usr/bin/bash
exec pg_isready -h 127.0.0.1
STATEOF
chmod +x "$PREFIX/bin/status-pg"

# --- (d) Start PG ---
echo ">>> [PG] Start PostgreSQL via start-pg"
if ! "$PREFIX/bin/start-pg" < /dev/null; then
    echo "!!! [PG] Start gagal. Log:"
    tail -50 "${PGLOG}" 2>/dev/null || true
    exit 1
fi

READY=0
for i in $(seq 1 30); do
    if pg_isready -h 127.0.0.1 -q; then
        READY=1
        break
    fi
    sleep 1
done
if [ "$READY" != "1" ]; then
    echo "!!! [PG] Server start tapi tidak menerima koneksi. Log:"
    tail -50 "${PGLOG}" 2>/dev/null || true
    exit 1
fi
echo ">>> [PG] PostgreSQL berhasil start & siap menerima koneksi ✓"

# --- (e) Role mac + database kasir_pos ---
echo ">>> [PG] Buat role mac & database kasir_pos"
PSQL="psql -U postgres -h 127.0.0.1 -d template1"
$PSQL -tc "SELECT 1 FROM pg_roles WHERE rolname='mac'" | grep -q 1 \
    || $PSQL -c "CREATE USER mac WITH SUPERUSER PASSWORD 'mac';"
$PSQL -tc "SELECT 1 FROM pg_database WHERE datname='kasir_pos'" | grep -q 1 \
    || $PSQL -c "CREATE DATABASE kasir_pos OWNER mac;"

echo ">>> [PG] Verifikasi koneksi ke kasir_pos"
psql -U mac -h 127.0.0.1 -d kasir_pos -tc "SELECT 'OK: kasir_pos siap';"

echo "=== 3. Cek / Install Ubuntu ==="
if proot-distro login ubuntu -- /bin/true >/dev/null 2>&1; then
    echo "Ubuntu sudah terpasang & berfungsi, lanjut..."
else
    echo "Ubuntu belum ada / rusak. Bersihkan dulu lalu install..."
    proot-distro remove ubuntu >/dev/null 2>&1 || true
    rm -rf "$PREFIX/var/lib/proot-distro/installed-rootfs/ubuntu" 2>/dev/null || true
    if ! proot-distro install ubuntu; then
        echo "Gagal install Ubuntu. Cek koneksi / ruang penyimpanan."
        exit 1
    fi
fi

echo "=== 4. Setup Go, ONNX Runtime, Tesseract di dalam Ubuntu ==="
proot-distro login ubuntu -- bash -s << 'UBUNTU_SETUP_SCRIPT'
set -e
export DEBIAN_FRONTEND=noninteractive
APT_OPTS="-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold"

echo ">>> Update apt & install base packages"
apt-get update -y < /dev/null
apt-get install -y $APT_OPTS \
    curl wget git build-essential gcc libc6-dev \
    tesseract-ocr tesseract-ocr-ind tesseract-ocr-eng \
    ca-certificates < /dev/null

# ================================================================
# GO 1.25 (ARM64)
# ================================================================
if [ ! -x /usr/local/go/bin/go ]; then
    echo ">>> Download Go 1.25.0..."
    wget -q https://go.dev/dl/go1.25.0.linux-arm64.tar.gz -O /tmp/go.tar.gz
    rm -rf /usr/local/go
    tar -C /usr/local -xzf /tmp/go.tar.gz
    rm -f /tmp/go.tar.gz
else
    echo ">>> Go sudah terpasang, skip download"
fi
grep -q '/usr/local/go/bin' /root/.bashrc 2>/dev/null \
    || echo 'export PATH=$PATH:/usr/local/go/bin' >> /root/.bashrc
export PATH=$PATH:/usr/local/go/bin

# ================================================================
# ONNX Runtime (ARM64)
# ================================================================
ORT_VERSION="1.20.1"
if [ ! -f /usr/local/lib/libonnxruntime.so ]; then
    echo ">>> Download ONNX Runtime ${ORT_VERSION}..."
    wget -q "https://github.com/microsoft/onnxruntime/releases/download/v${ORT_VERSION}/onnxruntime-linux-aarch64-${ORT_VERSION}.tgz" -O /tmp/ort.tgz
    tar -xzf /tmp/ort.tgz -C /tmp
    cp /tmp/onnxruntime-linux-aarch64-${ORT_VERSION}/lib/libonnxruntime.so* /usr/local/lib/
    ldconfig
    rm -rf /tmp/ort.tgz /tmp/onnxruntime-linux-aarch64-${ORT_VERSION}
fi

# ================================================================
# Sisa PostgreSQL versi lama di dalam Ubuntu: matikan & pasang
# pengingat supaya tidak salah pakai start-pg di sini.
# ================================================================
pkill -9 postgres 2>/dev/null || true
for c in start-pg stop-pg status-pg; do
    cat > "/usr/local/bin/$c" << 'STUBEOF'
#!/bin/bash
echo "PostgreSQL sekarang berjalan di TERMUX (bukan di Ubuntu)."
echo "Keluar dari Ubuntu (ketik: exit), lalu jalankan di Termux:"
echo "    start-pg | stop-pg | status-pg"
echo "Koneksi dari kasir-api: postgres://mac:mac@127.0.0.1:5432/kasir_pos?sslmode=disable"
STUBEOF
    chmod +x "/usr/local/bin/$c"
done

echo "=== Setup Ubuntu selesai! ==="
UBUNTU_SETUP_SCRIPT

echo ""
echo "===================================================="
echo "SETUP SELESAI!"
echo ""
echo "PostgreSQL (jalan di TERMUX):"
echo "  start-pg    -> nyalakan"
echo "  status-pg   -> cek (harus: accepting connections)"
echo "  stop-pg     -> matikan"
echo ""
echo "Menjalankan kasir-api:"
echo "  1. Di Termux:  start-pg"
echo "  2. Masuk Ubuntu:  proot-distro login ubuntu"
echo "  3. cd ke folder project, lalu: go run ./cmd/..."
echo "  4. Koneksi database:"
echo "     postgres://mac:mac@127.0.0.1:5432/kasir_pos?sslmode=disable"
echo "===================================================="