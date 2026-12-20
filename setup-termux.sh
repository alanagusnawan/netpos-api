#!/data/data/com.termux/files/usr/bin/bash
# ====================================================================
# Setup kasir-api di Termux (proot Ubuntu)  -- v8
#
# Perubahan v8 (dibanding v7):
#   - Laporan initdb lebih sering & lebih lengkap: tiap 10 detik tampil
#     waktu berjalan, ukuran data, status proses postgres, isi log.
#     (Log initdb sering kosong sampai selesai karena buffer; itu normal,
#     jadi status proses + ukuran data yang jadi patokan.)
#   - Kalau initdb mati cepat, errornya langsung tampil (cek tiap 5 detik,
#     tidak menunggu 15 detik), lengkap dengan kode keluar
#     (124 = kena timeout) dan isi folder data.
#   - initdb dijalankan dengan -d? TIDAK; log verbose tidak dipakai,
#     tapi seluruh output (stdout+stderr) disimpan di /tmp/initdb.log.
#   - Cek awal: ruang disk kosong, dan opsi io_method divalidasi lewat
#     "postgres -C io_method" sebelum dipakai (kalau tidak dikenal, dilewati).
#
# Perubahan v7 (tetap ada):
#   - Penanda <data>/.kasir_initdb_ok; cluster tanpa penanda dibuat ulang
#   - psql memakai -d template1
#
# Perubahan v6 (tetap ada):
#   - start-pg cek lewat pg_isready, bersihkan pid/socket basi
#   - status-pg, stop-pg yang aman
#
# Perubahan v5 (tetap ada):
#   - initdb dengan --no-sync dan (PG 18+) io_method=sync
#   - Opsi USE_NO_SECCOMP=1 kalau initdb macet
#
# Pemakaian:
#   bash setup-kasir.sh
#   USE_NO_SECCOMP=1 bash setup-kasir.sh
# ====================================================================
set -e

USE_NO_SECCOMP="${USE_NO_SECCOMP:-0}"
if [ "$USE_NO_SECCOMP" = "1" ]; then
    export PROOT_NO_SECCOMP=1
    echo ">>> PROOT_NO_SECCOMP=1 aktif"
fi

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
APT_OPTS="-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold"

# ================================================================
# Matikan pembuatan cluster otomatis oleh apt.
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
    curl wget git build-essential gcc libc6-dev procps \
    tesseract-ocr tesseract-ocr-ind tesseract-ocr-eng \
    ca-certificates < /dev/null

if ! dpkg -l postgresql 2>/dev/null | grep -q "^ii "; then
    echo ">>> Install PostgreSQL (fresh)"
    apt-get install -y $APT_OPTS postgresql postgresql-contrib < /dev/null
else
    echo ">>> PostgreSQL sudah terpasang, skip apt install"
fi

# ================================================================
# LD_PRELOAD LIBRARY
# Membuat proses PostgreSQL mengira dia berjalan sebagai uid 1000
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

# LD_PRELOAD TIDAK di-export global. Hanya dipakai lewat $PGRUN.
PGRUN="env LD_PRELOAD=/usr/local/lib/nonroot.so"

# initdb butuh entri /etc/passwd untuk uid palsu 1000.
if ! getent passwd 1000 >/dev/null 2>&1; then
    echo ">>> Buat user dummy uid 1000 (dibutuhkan initdb)"
    useradd -u 1000 -M -d /nonexistent -s /usr/sbin/nologin pgfake 2>/dev/null \
        || echo "pgfake:x:1000:1000::/nonexistent:/usr/sbin/nologin" >> /etc/passwd
fi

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
# POSTGRESQL (v8)
# ================================================================
PG_VERSION=$(ls /usr/lib/postgresql/ 2>/dev/null | sort -V | tail -n1)
if [ -z "$PG_VERSION" ]; then
    echo "!!! [PG] Binary PostgreSQL tidak ditemukan di /usr/lib/postgresql"
    exit 1
fi
PG_MAJOR="${PG_VERSION%%.*}"
PG_BIN="/usr/lib/postgresql/${PG_VERSION}/bin"
PG_DATA="/var/lib/postgresql/${PG_VERSION}/main"
PG_ETC="/etc/postgresql/${PG_VERSION}/main"
INITDB_OK="${PG_DATA}/.kasir_initdb_ok"
echo ">>> [PG] Versi terdeteksi: ${PG_VERSION}"

# Lokasi postgresql.conf
if [ -f "${PG_DATA}/global/pg_control" ] && [ -f "${PG_ETC}/postgresql.conf" ]; then
    PG_CONF="${PG_ETC}/postgresql.conf"
else
    PG_CONF="${PG_DATA}/postgresql.conf"
fi

# --- (1) Buat cluster kalau belum ada / rusak ---
# Cluster dianggap utuh HANYA kalau ada penanda initdb sukses.
if [ -f "${INITDB_OK}" ] && [ -f "${PG_DATA}/global/pg_control" ] && [ -f "${PG_CONF}" ]; then
    echo ">>> [PG] Cluster sudah ada & utuh, dipakai ulang"
else
    if [ -d "${PG_DATA}" ] && [ -n "$(ls -A "${PG_DATA}" 2>/dev/null)" ]; then
        echo ">>> [PG] Cluster lama tidak lengkap (initdb tidak selesai) -> dibuat ulang"
    else
        echo ">>> [PG] Cluster belum ada -> buat baru dengan initdb"
    fi
    pkill -9 postgres 2>/dev/null || true
    pkill -9 initdb 2>/dev/null || true
    sleep 1
    rm -f /var/run/postgresql/.s.PGSQL.5432* 2>/dev/null || true
    rm -rf "${PG_DATA}" "${PG_ETC}"
    mkdir -p "${PG_DATA}" /var/run/postgresql /var/log/postgresql
    chmod 700 "${PG_DATA}"
    PG_CONF="${PG_DATA}/postgresql.conf"

    # [v8] Info awal: ruang disk kosong
    echo ">>> [PG] Ruang disk kosong: $(df -h /var/lib 2>/dev/null | awk 'NR==2{print $4}')"

    # Wrapper "postgres": langsung sukses untuk --check / -x0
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

    INITDB_SHARE=""
    if [ -d "/usr/share/postgresql/${PG_VERSION}" ]; then
        INITDB_SHARE="-L /usr/share/postgresql/${PG_VERSION}"
    fi

    # [v8] io_method hanya dipakai kalau PG 18+ DAN dikenali binary-nya
    EXTRA_SET=""
    if [ "${PG_MAJOR}" -ge 18 ] 2>/dev/null; then
        if $PGRUN "${PG_BIN}/postgres" -C io_method >/dev/null 2>&1 < /dev/null; then
            EXTRA_SET="--set=io_method=sync"
            echo ">>> [PG] io_method=sync dipakai saat initdb"
        else
            echo ">>> [PG] io_method tidak dikenali binary ini, dilewati"
        fi
    fi

    INITDB_LOG=/tmp/initdb.log
    : > "${INITDB_LOG}"
    echo ">>> [PG] Menjalankan initdb (bisa 2-10 menit di HP, JANGAN dihentikan)"
    echo "    Log lengkap: ${INITDB_LOG}"

    # shellcheck disable=SC2086
    $PGRUN timeout 900 "${PG_WRAP}/initdb" ${INITDB_SHARE} \
        -D "${PG_DATA}" -U postgres -E UTF8 --locale=C.UTF-8 --auth=trust \
        --no-sync \
        --set=shared_buffers=16MB \
        --set=max_connections=20 \
        --set=dynamic_shared_memory_type=mmap \
        --set=shared_memory_type=mmap \
        ${EXTRA_SET} < /dev/null > "${INITDB_LOG}" 2>&1 &
    IPID=$!

    # [v8] Pantau tiap 5 detik (cepat tahu kalau mati), laporan tiap 10 detik
    START_TS=$(date +%s)
    TICK=0
    while kill -0 "${IPID}" 2>/dev/null; do
        sleep 5
        TICK=$((TICK + 1))
        if [ $((TICK % 2)) -eq 0 ] && kill -0 "${IPID}" 2>/dev/null; then
            NOW=$(date +%s)
            ELAPSED=$((NOW - START_TS))
            LAST=$(tail -n 1 "${INITDB_LOG}" 2>/dev/null | cut -c1-50)
            SIZE=$(du -sk "${PG_DATA}" 2>/dev/null | cut -f1)
            PSINFO=$(ps -eo stat,time,args 2>/dev/null | grep -E '[p]ostgres' | head -n 1 | cut -c1-50 || true)
            echo "    ... ${ELAPSED}s | data: ${SIZE:-0} KB | proses: ${PSINFO:-tidak ada} | log: ${LAST:-kosong}"
        fi
    done

    IRC=0
    wait "${IPID}" || IRC=$?
    if [ "${IRC}" = "0" ]; then
        echo ">>> [PG] initdb selesai ✓"
        tail -n 5 "${INITDB_LOG}"
        # Penanda: initdb benar-benar sampai akhir
        touch "${INITDB_OK}"
    else
        echo "!!! [PG] initdb GAGAL. Kode keluar: ${IRC} (124 = kena timeout 900 detik)"
        echo "--- 40 baris terakhir /tmp/initdb.log ---"
        tail -n 40 "${INITDB_LOG}"
        echo "--- isi folder data ---"
        ls -la "${PG_DATA}" 2>/dev/null | head -n 30 || true
        echo ""
        echo "    Kirim tampilan di atas. Atau coba:  USE_NO_SECCOMP=1 bash setup-kasir.sh"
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
{
    echo "# >>> PROOT-OVERRIDE BEGIN (dibuat otomatis oleh skrip setup, jangan diedit)"
    echo "dynamic_shared_memory_type = mmap"
    echo "shared_memory_type = mmap"
    echo "shared_buffers = 16MB"
    echo "max_connections = 20"
    echo "unix_socket_directories = '/var/run/postgresql'"
    echo "listen_addresses = 'localhost'"
    if [ "${PG_MAJOR}" -ge 18 ] 2>/dev/null; then
        echo "io_method = sync"
    fi
    echo "# <<< PROOT-OVERRIDE END"
} >> "${PG_CONF}"

# --- (4) pg_hba.conf: trust ---
PG_HBA="$(dirname "${PG_CONF}")/pg_hba.conf"
cat > "${PG_HBA}" << 'HBAEOF'
local   all             all                                     trust
host    all             all             127.0.0.1/32            trust
host    all             all             ::1/128                 trust
HBAEOF

# --- (5) Simpan path ke file env + wrapper start-pg / stop-pg / status-pg ---
mkdir -p /usr/local/etc
cat > /usr/local/etc/kasir-pg.env << ENVEOF
PG_VERSION="${PG_VERSION}"
PG_BIN="${PG_BIN}"
PG_DATA="${PG_DATA}"
PG_CONF="${PG_CONF}"
ENVEOF

cat > /usr/local/bin/start-pg << 'STARTEOF'
#!/bin/bash
. /usr/local/etc/kasir-pg.env
mkdir -p /var/run/postgresql /var/log/postgresql
export LD_PRELOAD=/usr/local/lib/nonroot.so

if "${PG_BIN}/pg_isready" -h /var/run/postgresql -q; then
    echo "PostgreSQL sudah berjalan"
    exit 0
fi

# Server tidak merespons: buang sisa proses & file basi
pkill -9 -x postgres 2>/dev/null || true
sleep 1
rm -f "${PG_DATA}/postmaster.pid" /var/run/postgresql/.s.PGSQL.5432*

exec "${PG_BIN}/pg_ctl" -D "${PG_DATA}" -o "-c config_file=${PG_CONF}" \
    -l /var/log/postgresql/postgresql.log -w -t 60 start
STARTEOF
chmod +x /usr/local/bin/start-pg

cat > /usr/local/bin/stop-pg << 'STOPEOF'
#!/bin/bash
. /usr/local/etc/kasir-pg.env
export LD_PRELOAD=/usr/local/lib/nonroot.so
if ! "${PG_BIN}/pg_isready" -h /var/run/postgresql -q; then
    echo "PostgreSQL memang tidak berjalan"
    rm -f "${PG_DATA}/postmaster.pid" /var/run/postgresql/.s.PGSQL.5432*
    exit 0
fi
"${PG_BIN}/pg_ctl" -D "${PG_DATA}" -w -t 30 stop -m fast
STOPEOF
chmod +x /usr/local/bin/stop-pg

cat > /usr/local/bin/status-pg << 'STATEOF'
#!/bin/bash
. /usr/local/etc/kasir-pg.env
export LD_PRELOAD=/usr/local/lib/nonroot.so
"${PG_BIN}/pg_isready" -h /var/run/postgresql
STATEOF
chmod +x /usr/local/bin/status-pg

# --- (6) Start PG dengan diagnosa ---
echo ">>> [PG] Start PostgreSQL via start-pg"
if ! /usr/local/bin/start-pg < /dev/null; then
    echo "!!! [PG] Start gagal. Cek log:"
    tail -50 /var/log/postgresql/postgresql.log 2>/dev/null || true
    echo ""
    echo "Kemungkinan penyebab & solusi:"
    echo "  - shared_buffers masih terlalu besar -> turunkan ke 8MB di ${PG_CONF}"
    echo "      (ubah baris shared_buffers di blok PROOT-OVERRIDE)"
    echo "  - cluster rusak -> hapus ${PG_DATA} lalu jalankan skrip ini lagi"
    exit 1
fi

# Tunggu sampai benar-benar menerima koneksi (maks 30 detik)
READY=0
for i in $(seq 1 30); do
    if $PGRUN "${PG_BIN}/pg_isready" -h /var/run/postgresql -q; then
        READY=1
        break
    fi
    sleep 1
done
if [ "$READY" != "1" ]; then
    echo "!!! [PG] Server start tapi tidak menerima koneksi. Log:"
    tail -50 /var/log/postgresql/postgresql.log 2>/dev/null || true
    exit 1
fi
echo ">>> [PG] PostgreSQL berhasil start & siap menerima koneksi ✓"

# --- (7) Buat role mac + database kasir_pos ---
echo ">>> [PG] Buat role mac & database kasir_pos"
PSQL="${PG_BIN}/psql -U postgres -h /var/run/postgresql -d template1"
$PGRUN $PSQL -tc "SELECT 1 FROM pg_roles WHERE rolname='mac'" | grep -q 1 \
    || $PGRUN $PSQL -c "CREATE USER mac WITH SUPERUSER PASSWORD 'mac';"
$PGRUN $PSQL -tc "SELECT 1 FROM pg_database WHERE datname='kasir_pos'" | grep -q 1 \
    || $PGRUN $PSQL -c "CREATE DATABASE kasir_pos OWNER mac;"

echo ">>> [PG] Verifikasi koneksi ke kasir_pos"
$PGRUN "${PG_BIN}/psql" -U mac -h /var/run/postgresql -d kasir_pos -tc "SELECT 'OK: kasir_pos siap';"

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
echo "3. Cek status:  status-pg"
echo "4. Stop PostgreSQL:  stop-pg"
echo "5. Jalankan kasir-api:  cd ke folder project, lalu go run ./cmd/..."
echo "===================================================="