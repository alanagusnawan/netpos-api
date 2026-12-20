#!/data/data/com.termux/files/usr/bin/bash
set -e

echo "=== 1. Update Termux & Install proot-distro ==="
pkg update -y && pkg upgrade -y
pkg install -y proot-distro git curl wget

echo "=== 2. Cek / Install Ubuntu ==="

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

echo "=== 3. Setup Environment kasir-api di dalam Ubuntu ==="
proot-distro login ubuntu -- bash -s << 'UBUNTU_SETUP_SCRIPT'
set -e
export DEBIAN_FRONTEND=noninteractive

echo ">>> Update apt & install base packages"
apt-get update -y
apt-get install -y \
    curl wget git build-essential gcc libc6-dev \
    tesseract-ocr tesseract-ocr-ind tesseract-ocr-eng \
    ca-certificates

if ! dpkg -l postgresql 2>/dev/null | grep -q "^ii "; then
    echo ">>> Install PostgreSQL (fresh)"
    apt-get install -y postgresql postgresql-contrib
else
    echo ">>> PostgreSQL sudah terpasang, skip apt install"
fi

# ================================================================
# LD_PRELOAD LIBRARY (tidak berubah)
# ================================================================
echo ">>> Build LD_PRELOAD library..."
mkdir -p /usr/local/lib
cat > /usr/local/lib/nonroot.c << 'CEOF'
#define _GNU_SOURCE
#include <dlfcn.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <unistd.h>
#include <string.h>

#define FAKE_UID 1000
#define FAKE_GID 1000

uid_t geteuid(void) { return FAKE_UID; }
uid_t getuid(void)  { return FAKE_UID; }
gid_t getegid(void) { return FAKE_GID; }
gid_t getgid(void)  { return FAKE_GID; }

static int is_pg_path(const char *path) {
    return path && strncmp(path, "/var/lib/postgresql", 19) == 0;
}

int __xstat(int ver, const char *path, struct stat *buf) {
    static int (*real)(int, const char*, struct stat*) = NULL;
    if (!real) real = dlsym(RTLD_NEXT, "__xstat");
    if (!real) return -1;
    int r = real(ver, path, buf);
    if (r == 0 && is_pg_path(path)) { buf->st_uid = FAKE_UID; buf->st_gid = FAKE_GID; }
    return r;
}
int __lxstat(int ver, const char *path, struct stat *buf) {
    static int (*real)(int, const char*, struct stat*) = NULL;
    if (!real) real = dlsym(RTLD_NEXT, "__lxstat");
    if (!real) return -1;
    int r = real(ver, path, buf);
    if (r == 0 && is_pg_path(path)) { buf->st_uid = FAKE_UID; buf->st_gid = FAKE_GID; }
    return r;
}
int __xstat64(int ver, const char *path, struct stat64 *buf) {
    static int (*real)(int, const char*, struct stat64*) = NULL;
    if (!real) real = dlsym(RTLD_NEXT, "__xstat64");
    if (!real) return -1;
    int r = real(ver, path, buf);
    if (r == 0 && is_pg_path(path)) {
        struct stat *s = (struct stat*)buf;
        s->st_uid = FAKE_UID; s->st_gid = FAKE_GID;
    }
    return r;
}
int __lxstat64(int ver, const char *path, struct stat64 *buf) {
    static int (*real)(int, const char*, struct stat64*) = NULL;
    if (!real) real = dlsym(RTLD_NEXT, "__lxstat64");
    if (!real) return -1;
    int r = real(ver, path, buf);
    if (r == 0 && is_pg_path(path)) {
        struct stat *s = (struct stat*)buf;
        s->st_uid = FAKE_UID; s->st_gid = FAKE_GID;
    }
    return r;
}
int stat(const char *path, struct stat *buf) {
    static int (*real)(const char*, struct stat*) = NULL;
    if (!real) real = dlsym(RTLD_NEXT, "stat");
    if (!real) return -1;
    int r = real(path, buf);
    if (r == 0 && is_pg_path(path)) { buf->st_uid = FAKE_UID; buf->st_gid = FAKE_GID; }
    return r;
}
int lstat(const char *path, struct stat *buf) {
    static int (*real)(const char*, struct stat*) = NULL;
    if (!real) real = dlsym(RTLD_NEXT, "lstat");
    if (!real) return -1;
    int r = real(path, buf);
    if (r == 0 && is_pg_path(path)) { buf->st_uid = FAKE_UID; buf->st_gid = FAKE_GID; }
    return r;
}
int stat64(const char *path, struct stat64 *buf) {
    static int (*real)(const char*, struct stat64*) = NULL;
    if (!real) real = dlsym(RTLD_NEXT, "stat64");
    if (!real) return -1;
    int r = real(path, buf);
    if (r == 0 && is_pg_path(path)) {
        struct stat *s = (struct stat*)buf;
        s->st_uid = FAKE_UID; s->st_gid = FAKE_GID;
    }
    return r;
}
int lstat64(const char *path, struct stat64 *buf) {
    static int (*real)(const char*, struct stat64*) = NULL;
    if (!real) real = dlsym(RTLD_NEXT, "lstat64");
    if (!real) return -1;
    int r = real(path, buf);
    if (r == 0 && is_pg_path(path)) {
        struct stat *s = (struct stat*)buf;
        s->st_uid = FAKE_UID; s->st_gid = FAKE_GID;
    }
    return r;
}
int fstatat(int dirfd, const char *path, struct stat *buf, int flags) {
    static int (*real)(int, const char*, struct stat*, int) = NULL;
    if (!real) real = dlsym(RTLD_NEXT, "fstatat");
    if (!real) return -1;
    int r = real(dirfd, path, buf, flags);
    if (r == 0 && is_pg_path(path)) { buf->st_uid = FAKE_UID; buf->st_gid = FAKE_GID; }
    return r;
}
int statx(int dirfd, const char *path, int flags, unsigned int mask, struct statx *buf) {
    static int (*real)(int, const char*, int, unsigned int, struct statx*) = NULL;
    if (!real) real = dlsym(RTLD_NEXT, "statx");
    if (!real) return -1;
    int r = real(dirfd, path, flags, mask, buf);
    if (r == 0 && is_pg_path(path)) { buf->stx_uid = FAKE_UID; buf->stx_gid = FAKE_GID; }
    return r;
}
CEOF
gcc -shared -fPIC -O2 -o /usr/local/lib/nonroot.so /usr/local/lib/nonroot.c -ldl
chmod 755 /usr/local/lib/nonroot.so
echo ">>> LD_PRELOAD library built: /usr/local/lib/nonroot.so"
export LD_PRELOAD=/usr/local/lib/nonroot.so

# ================================================================
# GO 1.25 (ARM64)
# ================================================================
if ! command -v go >/dev/null 2>&1; then
    echo ">>> Download Go 1.25.0..."
    wget -q https://go.dev/dl/go1.25.0.linux-arm64.tar.gz -O /tmp/go.tar.gz
    rm -rf /usr/local/go
    tar -C /usr/local -xzf /tmp/go.tar.gz
    rm -f /tmp/go.tar.gz
    echo 'export PATH=$PATH:/usr/local/go/bin' >> /root/.bashrc
fi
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
# POSTGRESQL — versi diperbaiki
# [UPDATED] Perubahan vs versi lama:
#   - shared_buffers 16MB (dari 64MB) — lebih aman di proot
#   - shared_memory_type = mmap (eksplisit)
#   - max_connections = 20 — hemat shared memory
#   - pg_createcluster pakai --set=... supaya initdb tidak
#     auto-probe ("selecting default shared_buffers ...") yang
#     bisa hang di proot
#   - timeout 120 dtk buat pg_createcluster
#   - wrapper start-pg pakai -t 20 (bukan default 60s)
#   - diagnosa log kalau start gagal
# ================================================================

# [UPDATED] Opsi initdb yang aman untuk Termux/proot
PG_INITDB_OPTS="--set=shared_buffers=16MB --set=max_connections=20 --set=dynamic_shared_memory_type=none --set=shared_memory_type=mmap"

PG_VERSION=$(ls /etc/postgresql/ 2>/dev/null | sort -V | tail -n1)
if [ -z "$PG_VERSION" ]; then
    echo ">>> [PG] Tidak ada cluster, coba init ulang..."
    PG_VERSION=$(ls /usr/lib/postgresql/ 2>/dev/null | sort -V | tail -n1)
    [ -z "$PG_VERSION" ] && PG_VERSION=16
    # [UPDATED] --set mencegah initdb auto-probe shared_buffers (penyebab hang)
    #           timeout 120 mencegah skrip nyangkut kalau tetap hang
    if ! timeout 120 pg_createcluster "${PG_VERSION}" main -- ${PG_INITDB_OPTS}; then
        echo "!!! [PG] pg_createcluster timeout/gagal. Cek log:"
        tail -30 /var/log/postgresql/pg_createcluster-*.log 2>/dev/null || true
        exit 1
    fi
    PG_VERSION=$(ls /etc/postgresql/ 2>/dev/null | sort -V | tail -n1)
fi

PG_DATA="/var/lib/postgresql/${PG_VERSION}/main"
PG_CONF="/etc/postgresql/${PG_VERSION}/main/postgresql.conf"
PG_HBA="/etc/postgresql/${PG_VERSION}/main/pg_hba.conf"

# Deteksi cluster rusak
if [ ! -f "${PG_DATA}/PG_VERSION" ]; then
    echo ">>> [PG] Cluster rusak/tidak lengkap → reinit..."
    service postgresql stop 2>/dev/null || true
    pg_ctlcluster "${PG_VERSION}" main stop 2>/dev/null || true
    rm -rf "/var/lib/postgresql/${PG_VERSION}/main"
    rm -rf "/etc/postgresql/${PG_VERSION}/main"
    # [UPDATED] pakai --set + timeout juga di jalur reinit
    if ! timeout 120 pg_createcluster "${PG_VERSION}" main -- ${PG_INITDB_OPTS}; then
        echo "!!! [PG] pg_createcluster timeout/gagal saat reinit."
        tail -30 /var/log/postgresql/pg_createcluster-*.log 2>/dev/null || true
        exit 1
    fi
fi

if [ ! -f "${PG_DATA}/PG_VERSION" ]; then
    echo "!!! [PG] FATAL: pg_createcluster gagal. Cek log & jalankan manual."
    exit 1
fi

# Stop PG sebelum ubah config
service postgresql stop 2>/dev/null || true
pg_ctlcluster "${PG_VERSION}" main stop 2>/dev/null || true
# [UPDATED] bersihkan postgres liar yang bisa bikin start hang
pkill -9 postgres 2>/dev/null || true
sleep 1

# --- (1) chown root:root ---
echo ">>> [PG] chown -R root:root semua path PostgreSQL"
chown -R root:root /var/lib/postgresql
chown -R root:root /etc/postgresql
chown -R root:root /var/log/postgresql 2>/dev/null || true
chown -R root:root /var/run/postgresql 2>/dev/null || true

# --- (2) Freeze config ---
# [UPDATED] nilai lebih kecil + shared_memory_type eksplisit
echo ">>> [PG] Freeze config (shared_buffers=16MB, mmap, max_conn=20)"
sed -i -E "s|^[#[:space:]]*dynamic_shared_memory_type[[:space:]]*=.*|dynamic_shared_memory_type = none|" "$PG_CONF"
sed -i -E "s|^[#[:space:]]*shared_memory_type[[:space:]]*=.*|shared_memory_type = mmap|" "$PG_CONF"
sed -i -E "s|^[#[:space:]]*shared_buffers[[:space:]]*=.*|shared_buffers = 16MB|" "$PG_CONF"
sed -i -E "s|^[#[:space:]]*max_connections[[:space:]]*=.*|max_connections = 20|" "$PG_CONF"
sed -i -E "s|^[#[:space:]]*unix_socket_directories[[:space:]]*=.*|unix_socket_directories = '/var/run/postgresql'|" "$PG_CONF"
sed -i -E "s|^[#[:space:]]*listen_addresses[[:space:]]*=.*|listen_addresses = 'localhost'|" "$PG_CONF"
grep -q "^dynamic_shared_memory_type" "$PG_CONF" || echo "dynamic_shared_memory_type = none" >> "$PG_CONF"
grep -q "^shared_memory_type"          "$PG_CONF" || echo "shared_memory_type = mmap"          >> "$PG_CONF"
grep -q "^shared_buffers"              "$PG_CONF" || echo "shared_buffers = 16MB"              >> "$PG_CONF"
grep -q "^max_connections"             "$PG_CONF" || echo "max_connections = 20"               >> "$PG_CONF"
grep -q "^unix_socket_directories"     "$PG_CONF" || echo "unix_socket_directories = '/var/run/postgresql'" >> "$PG_CONF"
grep -q "^listen_addresses"            "$PG_CONF" || echo "listen_addresses = 'localhost'"     >> "$PG_CONF"

# --- (3) pg_hba.conf: trust ---
cat > "$PG_HBA" << 'HBAEOF'
local   all             all                                     trust
host    all             all             127.0.0.1/32            trust
host    all             all             ::1/128                 trust
HBAEOF
chown root:root "$PG_HBA"

# --- (4) Disable autostart ---
echo "manual" > "/etc/postgresql/${PG_VERSION}/main/start.conf"

# --- (5) Wrapper start-pg / stop-pg ---
# [UPDATED] tambah -t 20 supaya gagal cepat, tidak hang 60 dtk
cat > /usr/local/bin/start-pg << 'STARTEOF'
#!/bin/bash
set -e
PG_VERSION=$(ls /etc/postgresql/ | sort -V | tail -n1)
PG_DATA="/var/lib/postgresql/${PG_VERSION}/main"
PG_CONF="/etc/postgresql/${PG_VERSION}/main/postgresql.conf"
export LD_PRELOAD=/usr/local/lib/nonroot.so
exec /usr/lib/postgresql/${PG_VERSION}/bin/pg_ctl \
    -D "${PG_DATA}" -o "-c config_file=${PG_CONF}" \
    -l /var/log/postgresql/postgresql.log -w -t 20 start
STARTEOF
chmod +x /usr/local/bin/start-pg

cat > /usr/local/bin/stop-pg << 'STOPEOF'
#!/bin/bash
set -e
PG_VERSION=$(ls /etc/postgresql/ | sort -V | tail -n1)
PG_DATA="/var/lib/postgresql/${PG_VERSION}/main"
export LD_PRELOAD=/usr/local/lib/nonroot.so
/usr/lib/postgresql/${PG_VERSION}/bin/pg_ctl -D "${PG_DATA}" -w -t 20 stop -m fast
STOPEOF
chmod +x /usr/local/bin/stop-pg

# --- (6) Start PG dengan diagnosa ---
# [UPDATED] kalau gagal, langsung cetak log + saran, tidak lanjut buta
echo ">>> [PG] Start PostgreSQL via start-pg"
if ! /usr/local/bin/start-pg; then
    echo "!!! [PG] Start gagal. Cek log:"
    tail -50 /var/log/postgresql/postgresql.log 2>/dev/null || true
    echo ""
    echo "Kemungkinan penyebab & solusi:"
    echo "  - shared_buffers masih terlalu besar → turunkan ke 8MB:"
    echo "      sed -i -E 's|^shared_buffers.*|shared_buffers = 8MB|' $PG_CONF"
    echo "  - proses postgres lama nyangkut → pkill -9 postgres"
    echo "  - dynamic_shared_memory_type belum none → cek $PG_CONF"
    echo "  - initdb sempat hang → proot-distro remove ubuntu, install ulang"
    exit 1
fi
echo ">>> [PG] PostgreSQL berhasil start ✓"

# --- (7) Buat role mac + database kasir_pos ---
echo ">>> [PG] Buat role mac & database kasir_pos"
psql -U postgres -h /var/run/postgresql -tc "SELECT 1 FROM pg_roles WHERE rolname='mac'" | grep -q 1 \
    || psql -U postgres -h /var/run/postgresql -c "CREATE USER mac WITH SUPERUSER PASSWORD 'mac';"
psql -U postgres -h /var/run/postgresql -tc "SELECT 1 FROM pg_database WHERE datname='kasir_pos'" | grep -q 1 \
    || psql -U postgres -h /var/run/postgresql -c "CREATE DATABASE kasir_pos OWNER mac;"

echo "=== Setup Ubuntu selesai! ==="
UBUNTU_SETUP_SCRIPT

echo ""
echo "===================================================="
echo "SETUP TERMUX SELESAI!"
echo ""
echo "Langkah menjalankan kasir-api:"
echo "1. Masuk Ubuntu:  proot-distro login ubuntu"
echo "2. Start PostgreSQL:  start-pg"
echo "   (JANGAN pakai 'service postgresql start')"
echo "3. Stop PostgreSQL:  stop-pg"
echo "4. Jalankan kasir-api:  cd ke folder project, lalu go run ./cmd/..."
echo "===================================================="