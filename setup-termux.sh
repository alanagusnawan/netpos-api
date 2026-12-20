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

# Opsi dpkg supaya tidak pernah bertanya soal file konfigurasi
# (kalau bertanya, dia akan "memakan" isi skrip dari stdin)
APT_OPTS="-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold"

# ================================================================
# [v3] Matikan pembuatan cluster otomatis oleh apt.
# Cluster bawaan apt dibuat dengan setting default dan sering
# hang / gagal di proot. Cluster kita buat sendiri di bawah.
# ================================================================
echo ">>> Nonaktifkan auto-create cluster PostgreSQL dari apt"
mkdir -p /etc/postgresql-common
CC_CONF=/etc/postgresql-common/createcluster.conf
touch "$CC_CONF"
if grep -qE '^[#[:space:]]*create_main_cluster' "$CC_CONF"; then
    sed -i -E 's|^[#[:space:]]*create_main_cluster.*|create_main_cluster = false|' "$CC_CONF"
else
    echo "create_main_cluster = false" >> "$CC_CONF"
fi

echo ">>> Update apt & install base packages"
apt-get update -y < /dev/null
apt-get install -y $APT_OPTS \
    curl wget git build-essential gcc libc6-dev \
    tesseract-ocr tesseract-ocr-ind tesseract-ocr-eng \
    ca-certificates < /dev/null

if ! dpkg -l postgresql 2>/dev/null | grep -q "^ii "; then
    echo ">>> Install PostgreSQL (fresh)"
    apt-get install -y $APT_OPTS postgresql postgresql-contrib < /dev/null
else
    echo ">>> PostgreSQL sudah terpasang, skip apt install"
fi

# ================================================================
# LD_PRELOAD LIBRARY (tidak berubah)
# Membuat proses PostgreSQL mengira dia berjalan sebagai uid 1000
# (bukan root), karena PostgreSQL menolak berjalan sebagai root.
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

# [v3] LD_PRELOAD TIDAK lagi di-export global. Hanya dipakai lewat
#      $PGRUN untuk perintah PostgreSQL (initdb, pg_ctl, postgres).
PGRUN="env LD_PRELOAD=/usr/local/lib/nonroot.so"

# [v3] initdb butuh entri /etc/passwd untuk uid palsu 1000.
#      (pg_createcluster gagal tanpa ini: "invalid group ''")
if ! getent passwd 1000 >/dev/null 2>&1; then
    echo ">>> Buat user dummy uid 1000 (dibutuhkan initdb)"
    useradd -u 1000 -M -d /nonexistent -s /usr/sbin/nologin pgfake 2>/dev/null \
        || echo "pgfake:x:1000:1000::/nonexistent:/usr/sbin/nologin" >> /etc/passwd
fi

# ================================================================
# GO 1.25 (ARM64)
# ================================================================
# [v3] cek file langsung, bukan 'command -v go' (PATH belum berisi
#      /usr/local/go/bin di shell non-interaktif -> download ulang terus)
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
# POSTGRESQL  (v3)
# Perubahan vs versi sebelumnya:
#   - BUG UTAMA: dynamic_shared_memory_type=none sudah dihapus sejak
#     PostgreSQL 11. Di PG 18 nilai itu bikin initdb GAGAL dan
#     cluster dihapus -> "No PostgreSQL clusters exist".
#     Diganti dengan mmap (aman untuk proot, tidak butuh /dev/shm).
#   - pg_createcluster diganti initdb langsung di bawah LD_PRELOAD
#     (pg_createcluster gagal karena uid palsu tidak punya entri passwd)
#   - Config tidak lagi diedit pakai sed; override ditambahkan di
#     akhir postgresql.conf (nilai terakhir yang dipakai PostgreSQL)
#   - Versi PG dideteksi dari /usr/lib/postgresql (bukan /etc)
#   - [v4] initdb menggantung di 'selecting default "shared_buffers"'
#     (tebakan otomatis lewat "postgres --check" macet di proot).
#     Dilewati lewat wrapper postgres + salinan initdb (lihat bawah).
#   - [v4] PG 18+: io_method = sync
# ================================================================
PG_VERSION=$(ls /usr/lib/postgresql/ 2>/dev/null | sort -V | tail -n1)
if [ -z "$PG_VERSION" ]; then
    echo "!!! [PG] Binary PostgreSQL tidak ditemukan di /usr/lib/postgresql"
    exit 1
fi
PG_BIN="/usr/lib/postgresql/${PG_VERSION}/bin"
PG_DATA="/var/lib/postgresql/${PG_VERSION}/main"
PG_ETC="/etc/postgresql/${PG_VERSION}/main"
echo ">>> [PG] Versi terdeteksi: ${PG_VERSION}"

# Lokasi postgresql.conf: layout Debian (/etc) kalau cluster lama masih ada,
# selain itu di dalam data dir (layout bawaan initdb).
if [ -f "${PG_DATA}/global/pg_control" ] && [ -f "${PG_ETC}/postgresql.conf" ]; then
    PG_CONF="${PG_ETC}/postgresql.conf"
else
    PG_CONF="${PG_DATA}/postgresql.conf"
fi

# --- (1) Buat cluster kalau belum ada / rusak ---
# pg_control = file terakhir yang ditulis initdb, jadi penanda cluster utuh
if [ -f "${PG_DATA}/global/pg_control" ] && [ -f "${PG_CONF}" ]; then
    echo ">>> [PG] Cluster sudah ada & utuh, dipakai ulang"
else
    echo ">>> [PG] Cluster belum ada / rusak -> buat baru dengan initdb"
    pkill -9 postgres 2>/dev/null || true
    sleep 1
    rm -rf "${PG_DATA}" "${PG_ETC}"
    mkdir -p "${PG_DATA}" /var/run/postgresql /var/log/postgresql
    chmod 700 "${PG_DATA}"
    PG_CONF="${PG_DATA}/postgresql.conf"

    # [v4] initdb menebak max_connections & shared_buffers dengan menjalankan
    #      "postgres --check" berkali-kali. Di proot proses ini MENGGANTUNG
    #      (berhenti di: selecting default "shared_buffers" ...).
    #      --set TIDAK melewati tebakan itu. Solusi: salin initdb ke folder
    #      sendiri bersama wrapper "postgres" yang langsung sukses untuk
    #      --check / -x0, dan meneruskan perintah lain ke postgres asli.
    PG_WRAP="/usr/lib/postgresql/${PG_VERSION}/binwrap"
    rm -rf "${PG_WRAP}"
    mkdir -p "${PG_WRAP}"
    cp "${PG_BIN}/initdb" "${PG_WRAP}/initdb"
    cat > "${PG_WRAP}/postgres" << WRAPEOF
#!/bin/sh
for a in "\$@"; do
    case "\$a" in
        --check|-x0) exit 0 ;;
    esac
done
exec ${PG_BIN}/postgres "\$@"
WRAPEOF
    chmod +x "${PG_WRAP}/initdb" "${PG_WRAP}/postgres"

    # initdb hasil salinan tidak bisa menebak lokasi folder share -> beri -L
    INITDB_SHARE=""
    if [ -d "/usr/share/postgresql/${PG_VERSION}" ]; then
        INITDB_SHARE="-L /usr/share/postgresql/${PG_VERSION}"
    fi

    if ! $PGRUN timeout 180 "${PG_WRAP}/initdb" ${INITDB_SHARE} \
            -D "${PG_DATA}" -U postgres -E UTF8 --locale=C.UTF-8 --auth=trust \
            --set=shared_buffers=16MB \
            --set=max_connections=20 \
            --set=dynamic_shared_memory_type=mmap \
            --set=shared_memory_type=mmap < /dev/null; then
        echo "!!! [PG] initdb gagal / timeout (lihat pesan error di atas)."
        echo "    Catat tulisan terakhir yang muncul (tahap mana yang macet)."
        rm -rf "${PG_DATA}" "${PG_WRAP}"
        exit 1
    fi
    rm -rf "${PG_WRAP}"
fi

if [ ! -f "${PG_CONF}" ]; then
    echo "!!! [PG] FATAL: ${PG_CONF} tidak ada setelah initdb."
    exit 1
fi

# --- (2) chown root:root ---
echo ">>> [PG] chown -R root:root semua path PostgreSQL"
chown -R root:root /var/lib/postgresql 2>/dev/null || true
chown -R root:root /var/log/postgresql 2>/dev/null || true
chown -R root:root /var/run/postgresql 2>/dev/null || true

# --- (3) Freeze config: override ditaruh di akhir file ---
echo ">>> [PG] Freeze config (shared_buffers=16MB, mmap, max_conn=20)"
sed -i '/^# >>> PROOT-OVERRIDE BEGIN/,/^# <<< PROOT-OVERRIDE END/d' "${PG_CONF}"
cat >> "${PG_CONF}" << 'CONFEOF'
# >>> PROOT-OVERRIDE BEGIN (dibuat otomatis oleh skrip setup, jangan diedit)
dynamic_shared_memory_type = mmap
shared_memory_type = mmap
shared_buffers = 16MB
max_connections = 20
unix_socket_directories = '/var/run/postgresql'
listen_addresses = 'localhost'
# <<< PROOT-OVERRIDE END
CONFEOF
# [v4] PG 18+: pakai I/O sinkron (tanpa proses io worker) -> lebih ringan di proot
if [ "${PG_VERSION%%.*}" -ge 18 ] 2>/dev/null; then
    sed -i '/^# <<< PROOT-OVERRIDE END/i io_method = sync' "${PG_CONF}"
fi

# --- (4) pg_hba.conf: trust ---
PG_HBA="$(dirname "${PG_CONF}")/pg_hba.conf"
cat > "${PG_HBA}" << 'HBAEOF'
local   all             all                                     trust
host    all             all             127.0.0.1/32            trust
host    all             all             ::1/128                 trust
HBAEOF

# --- (5) Simpan path ke file env + wrapper start-pg / stop-pg ---
mkdir -p /usr/local/etc
cat > /usr/local/etc/kasir-pg.env << ENVEOF
PG_VERSION="${PG_VERSION}"
PG_BIN="${PG_BIN}"
PG_DATA="${PG_DATA}"
PG_CONF="${PG_CONF}"
ENVEOF

cat > /usr/local/bin/start-pg << 'STARTEOF'
#!/bin/bash
set -e
. /usr/local/etc/kasir-pg.env
mkdir -p /var/run/postgresql /var/log/postgresql
export LD_PRELOAD=/usr/local/lib/nonroot.so
if "${PG_BIN}/pg_ctl" -D "${PG_DATA}" status >/dev/null 2>&1; then
    echo "PostgreSQL sudah berjalan"
    exit 0
fi
exec "${PG_BIN}/pg_ctl" -D "${PG_DATA}" -o "-c config_file=${PG_CONF}" \
    -l /var/log/postgresql/postgresql.log -w -t 20 start
STARTEOF
chmod +x /usr/local/bin/start-pg

cat > /usr/local/bin/stop-pg << 'STOPEOF'
#!/bin/bash
set -e
. /usr/local/etc/kasir-pg.env
export LD_PRELOAD=/usr/local/lib/nonroot.so
"${PG_BIN}/pg_ctl" -D "${PG_DATA}" -w -t 20 stop -m fast
STOPEOF
chmod +x /usr/local/bin/stop-pg

# --- (6) Start PG dengan diagnosa ---
echo ">>> [PG] Start PostgreSQL via start-pg"
if ! /usr/local/bin/start-pg < /dev/null; then
    echo "!!! [PG] Start gagal. Cek log:"
    tail -50 /var/log/postgresql/postgresql.log 2>/dev/null || true
    echo ""
    echo "Kemungkinan penyebab & solusi:"
    echo "  - shared_buffers masih terlalu besar -> turunkan ke 8MB di ${PG_CONF}"
    echo "      (ubah baris shared_buffers di blok PROOT-OVERRIDE)"
    echo "  - proses postgres lama nyangkut -> pkill -9 postgres"
    echo "  - cluster rusak -> hapus ${PG_DATA} lalu jalankan skrip ini lagi"
    exit 1
fi
echo ">>> [PG] PostgreSQL berhasil start ✓"

# --- (7) Buat role mac + database kasir_pos ---
echo ">>> [PG] Buat role mac & database kasir_pos"
PSQL="${PG_BIN}/psql -U postgres -h /var/run/postgresql"
$PSQL -tc "SELECT 1 FROM pg_roles WHERE rolname='mac'" | grep -q 1 \
    || $PSQL -c "CREATE USER mac WITH SUPERUSER PASSWORD 'mac';"
$PSQL -tc "SELECT 1 FROM pg_database WHERE datname='kasir_pos'" | grep -q 1 \
    || $PSQL -c "CREATE DATABASE kasir_pos OWNER mac;"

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