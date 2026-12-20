#!/data/data/com.termux/files/usr/bin/bash
# ====================================================================
# Auto-start kasir-api  -- v2  (jalankan di Termux; aman diulang)
#
# Perubahan v2:
#   - BUG: kasir-up mencari project di /root/netpos-api DALAM Ubuntu,
#     padahal project ada di Termux (~/netpos-api). Sekarang kasir-up
#     mendeteksi lokasi project otomatis:
#       1) folder Termux  (APP_DIR_TERMUX, default ~/netpos-api)
#          -> di-"bind" ke /workspace/app di dalam Ubuntu
#       2) folder di dalam Ubuntu (APP_DIR, default /root/netpos-api)
#     Kalau keduanya tidak ada, pesan error menunjukkan kedua lokasi.
#   - Pengaturan lama di ~/.kasir/autostart.conf tetap dipakai; baris
#     APP_DIR_TERMUX ditambahkan otomatis kalau belum ada.
#
# Hasil:
#   1. Device menyala  -> Termux jalan otomatis (butuh app Termux:Boot)
#                         -> PostgreSQL + kasir-api otomatis hidup
#   2. Termux dibuka   -> PostgreSQL + kasir-api otomatis hidup
#   3. Perintah manual:  kasir-up | kasir-down | kasir-status | kasir-log
#
# Pemakaian:
#   bash setup-autostart.sh
# ====================================================================
set -e

STATE="$HOME/.kasir"
CONF="$STATE/autostart.conf"
mkdir -p "$STATE" "$HOME/.termux/boot"

echo "=== 1. Pastikan paket dasar terpasang ==="
pkg install -y termux-tools procps >/dev/null 2>&1 || true

# --------------------------------------------------------------------
# 2. File pengaturan
# --------------------------------------------------------------------
echo "=== 2. File pengaturan ==="
if [ -f "$CONF" ]; then
    echo ">>> $CONF sudah ada, isi lama dipertahankan"
    if ! grep -q '^APP_DIR_TERMUX=' "$CONF"; then
        cat >> "$CONF" << 'ADDEOF'

# [v2] Folder project DI TERMUX. Kalau folder ini ada, dipakai lebih dulu
# (di-bind ke /workspace/app di dalam Ubuntu).
APP_DIR_TERMUX="$HOME/netpos-api"
ADDEOF
        echo ">>> Baris APP_DIR_TERMUX ditambahkan ke $CONF"
    fi
else
cat > "$CONF" << 'CONFEOF'
# ============================================================
# Pengaturan auto-start kasir-api  (dibaca oleh kasir-up)
# ============================================================

# 1 = jalankan kasir-api otomatis, 0 = hanya PostgreSQL
APP_AUTOSTART=1

# Folder project DI TERMUX. Kalau folder ini ada, dipakai lebih dulu
# (di-bind ke /workspace/app di dalam Ubuntu).
APP_DIR_TERMUX="$HOME/netpos-api"

# Cadangan: folder project DI DALAM Ubuntu (dipakai kalau folder
# Termux di atas tidak ada)
APP_DIR="/root/netpos-api"

# Perintah menjalankan app (dijalankan di dalam folder project, di Ubuntu).
# 'go' sudah ada di PATH. Contoh:
#   APP_CMD="go run ./cmd/..."          (compile tiap start, lambat)
#   APP_CMD="./kasir-api"               (binary hasil: go build -o kasir-api ./cmd/...)
APP_CMD="go run ./cmd/..."

# Variabel lingkungan tambahan untuk app (opsional), contoh:
# APP_ENV="export DATABASE_URL='postgres://mac:mac@127.0.0.1:5432/kasir_pos?sslmode=disable'"
APP_ENV=""

# Maksimal detik menunggu PostgreSQL siap sebelum app dijalankan
PG_WAIT=40
CONFEOF
    echo ">>> Dibuat: $CONF"
fi

# --------------------------------------------------------------------
# 3. kasir-up / kasir-down / kasir-status / kasir-log
# --------------------------------------------------------------------
echo "=== 3. Perintah kasir-up / kasir-down / kasir-status / kasir-log ==="
cat > "$PREFIX/bin/kasir-up" << 'UPEOF'
#!/data/data/com.termux/files/usr/bin/bash
# Nyalakan PostgreSQL + kasir-api. Aman dipanggil berulang kali.
STATE="$HOME/.kasir"
CONF="$STATE/autostart.conf"
mkdir -p "$STATE"
[ -f "$CONF" ] && . "$CONF"

APP_AUTOSTART="${APP_AUTOSTART:-1}"
APP_DIR_TERMUX="${APP_DIR_TERMUX:-$HOME/netpos-api}"
APP_DIR="${APP_DIR:-/root/netpos-api}"
APP_CMD="${APP_CMD:-go run ./cmd/...}"
APP_ENV="${APP_ENV:-}"
PG_WAIT="${PG_WAIT:-40}"

UBUNTU_ROOT="$PREFIX/var/lib/proot-distro/installed-rootfs/ubuntu"
LOG="$STATE/kasir-api.log"
PIDF="$STATE/kasir-api.pid"
LOCK="$STATE/up.lock"

QUIET=0
[ "$1" = "--quiet" ] && QUIET=1
say() { [ "$QUIET" = "1" ] || echo "$@"; }

# Kunci supaya beberapa sesi Termux tidak menjalankan ini bersamaan
if ! mkdir "$LOCK" 2>/dev/null; then
    if [ -n "$(find "$LOCK" -maxdepth 0 -mmin +3 2>/dev/null)" ]; then
        rm -rf "$LOCK"
        mkdir "$LOCK" 2>/dev/null || exit 0
    else
        say ">>> kasir-up sedang berjalan di sesi lain, lewati."
        exit 0
    fi
fi
trap 'rm -rf "$LOCK"' EXIT

# Cegah Android mematikan Termux saat layar mati
termux-wake-lock 2>/dev/null || true

# ---- PostgreSQL ----
say ">>> PostgreSQL..."
start-pg >> "$STATE/boot.log" 2>&1 || say "!!! start-pg gagal, lihat $STATE/boot.log"

READY=0
for i in $(seq 1 "$PG_WAIT"); do
    if pg_isready -h 127.0.0.1 -q; then READY=1; break; fi
    sleep 1
done
if [ "$READY" = "1" ]; then
    say "    PostgreSQL siap ✓"
else
    say "!!! PostgreSQL belum siap setelah ${PG_WAIT} detik. App tidak dijalankan."
    exit 1
fi

# ---- kasir-api ----
if [ "$APP_AUTOSTART" != "1" ]; then
    say ">>> APP_AUTOSTART=0, kasir-api tidak dijalankan."
    exit 0
fi

if [ -f "$PIDF" ] && kill -0 "$(cat "$PIDF" 2>/dev/null)" 2>/dev/null; then
    say ">>> kasir-api sudah berjalan (PID $(cat "$PIDF"))"
    exit 0
fi

# Tentukan lokasi project
BIND_ARGS=()
if [ -d "$APP_DIR_TERMUX" ]; then
    mkdir -p "$UBUNTU_ROOT/workspace/app"
    BIND_ARGS=(--bind "$APP_DIR_TERMUX:/workspace/app")
    INSIDE_DIR="/workspace/app"
    say ">>> Project: $APP_DIR_TERMUX (Termux) -> $INSIDE_DIR (Ubuntu)"
elif [ -d "$UBUNTU_ROOT$APP_DIR" ]; then
    INSIDE_DIR="$APP_DIR"
    say ">>> Project: $APP_DIR (di dalam Ubuntu)"
else
    say "!!! Folder project tidak ditemukan. Sudah dicek:"
    say "      Termux : $APP_DIR_TERMUX"
    say "      Ubuntu : $APP_DIR"
    say "    Perbaiki APP_DIR_TERMUX / APP_DIR di: nano ~/.kasir/autostart.conf"
    exit 1
fi

say ">>> Menjalankan kasir-api di Ubuntu..."
echo "=== $(date '+%F %T') start kasir-api ($INSIDE_DIR) ===" >> "$LOG"

# proot harus tetap hidup selama app jalan, jadi dijalankan di background
# dari Termux. Argumen: $0=folder, $1=APP_ENV, $2=APP_CMD
nohup proot-distro login ubuntu "${BIND_ARGS[@]}" -- bash -c '
export PATH=$PATH:/usr/local/go/bin
cd "$0" || { echo "Folder $0 tidak ada"; exit 1; }
eval "$1"
eval "exec $2"
' "$INSIDE_DIR" "$APP_ENV" "$APP_CMD" >> "$LOG" 2>&1 &
echo $! > "$PIDF"

sleep 4
if kill -0 "$(cat "$PIDF")" 2>/dev/null; then
    say "    kasir-api berjalan (PID $(cat "$PIDF")) ✓"
    say "    Log: kasir-log"
else
    say "!!! kasir-api langsung berhenti. 15 baris terakhir log:"
    tail -n 15 "$LOG" 2>/dev/null
    rm -f "$PIDF"
    exit 1
fi
UPEOF
chmod +x "$PREFIX/bin/kasir-up"

cat > "$PREFIX/bin/kasir-down" << 'DOWNEOF'
#!/data/data/com.termux/files/usr/bin/bash
# Matikan kasir-api + PostgreSQL
STATE="$HOME/.kasir"
PIDF="$STATE/kasir-api.pid"

if [ -f "$PIDF" ]; then
    PID="$(cat "$PIDF" 2>/dev/null)"
    if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
        echo ">>> Menghentikan kasir-api (PID $PID)..."
        kill "$PID" 2>/dev/null || true
        for i in 1 2 3 4 5; do
            kill -0 "$PID" 2>/dev/null || break
            sleep 1
        done
        kill -9 "$PID" 2>/dev/null || true
    fi
    rm -f "$PIDF"
fi
echo ">>> Menghentikan PostgreSQL..."
stop-pg
termux-wake-unlock 2>/dev/null || true
echo "Selesai."
DOWNEOF
chmod +x "$PREFIX/bin/kasir-down"

cat > "$PREFIX/bin/kasir-status" << 'STATEOF'
#!/data/data/com.termux/files/usr/bin/bash
STATE="$HOME/.kasir"
PIDF="$STATE/kasir-api.pid"
echo -n "PostgreSQL : "
pg_isready -h 127.0.0.1 || true
echo -n "kasir-api  : "
if [ -f "$PIDF" ] && kill -0 "$(cat "$PIDF" 2>/dev/null)" 2>/dev/null; then
    echo "berjalan (PID $(cat "$PIDF"))"
else
    echo "TIDAK berjalan"
fi
STATEOF
chmod +x "$PREFIX/bin/kasir-status"

cat > "$PREFIX/bin/kasir-log" << 'LOGEOF'
#!/data/data/com.termux/files/usr/bin/bash
# kasir-log        -> 50 baris terakhir
# kasir-log -f     -> ikuti log (Ctrl+C untuk berhenti)
LOG="$HOME/.kasir/kasir-api.log"
if [ "$1" = "-f" ]; then
    exec tail -n 50 -f "$LOG"
fi
tail -n 50 "$LOG"
LOGEOF
chmod +x "$PREFIX/bin/kasir-log"

# --------------------------------------------------------------------
# 4. Auto-start saat Termux dibuka (hook di ~/.bashrc)
# --------------------------------------------------------------------
echo "=== 4. Auto-start saat Termux dibuka ==="
BASHRC="$HOME/.bashrc"
touch "$BASHRC"
sed -i '/^# >>> KASIR-AUTOSTART BEGIN/,/^# <<< KASIR-AUTOSTART END/d' "$BASHRC"
cat >> "$BASHRC" << 'RCEOF'
# >>> KASIR-AUTOSTART BEGIN (dibuat oleh setup-autostart.sh)
if [[ $- == *i* ]] && [ -z "$KASIR_AUTOSTART_DONE" ]; then
    export KASIR_AUTOSTART_DONE=1
    echo "[kasir] memeriksa & menyalakan PostgreSQL + kasir-api di latar belakang..."
    ( kasir-up --quiet >> "$HOME/.kasir/boot.log" 2>&1 & )
    echo "[kasir] cek hasil: kasir-status | log: kasir-log"
fi
# <<< KASIR-AUTOSTART END
RCEOF
echo ">>> Hook ditambahkan ke $BASHRC"

# --------------------------------------------------------------------
# 5. Auto-start saat device menyala (Termux:Boot)
# --------------------------------------------------------------------
echo "=== 5. Auto-start saat device menyala (Termux:Boot) ==="
cat > "$HOME/.termux/boot/kasir-boot.sh" << 'BOOTEOF'
#!/data/data/com.termux/files/usr/bin/sh
# Dijalankan oleh Termux:Boot saat device selesai booting
termux-wake-lock
sleep 10
/data/data/com.termux/files/usr/bin/kasir-up --quiet >> "$HOME/.kasir/boot.log" 2>&1
BOOTEOF
chmod +x "$HOME/.termux/boot/kasir-boot.sh"
echo ">>> Dibuat: ~/.termux/boot/kasir-boot.sh"

if pm list packages 2>/dev/null | grep -q "com.termux.boot"; then
    echo ">>> Termux:Boot terdeteksi terpasang ✓"
else
    echo "!!! Termux:Boot belum terdeteksi. Langkah manual di bawah wajib dilakukan."
fi

echo ""
echo "===================================================="
echo "AUTO-START TERPASANG!"
echo ""
echo "LANGKAH MANUAL (sekali saja, tidak bisa lewat skrip):"
echo "  1. Pasang aplikasi 'Termux:Boot' dari sumber yang SAMA dengan"
echo "     Termux-mu (F-Droid atau GitHub). Jangan campur dengan versi"
echo "     Play Store, tanda tangannya berbeda dan tidak akan jalan."
echo "  2. BUKA aplikasi Termux:Boot satu kali (agar aktif)."
echo "  3. Pengaturan Android > Aplikasi > Termux dan Termux:Boot >"
echo "     Baterai > pilih 'Tanpa batasan' (Unrestricted)."
echo "     Di HP tertentu (Xiaomi, Oppo, Vivo, Samsung) juga aktifkan"
echo "     'Mulai otomatis' / 'Auto-start' untuk keduanya."
echo "  4. Kunci Termux di layar Recent Apps agar tidak dibersihkan."
echo "  (Catatan: 'Termux:Boot' itu nama aplikasi, bukan perintah terminal.)"
echo ""
echo "PERIKSA PENGATURAN:"
echo "  nano ~/.kasir/autostart.conf"
echo "  (pastikan APP_DIR_TERMUX dan APP_CMD sesuai project-mu)"
echo ""
echo "PERINTAH:"
echo "  kasir-up      nyalakan semua"
echo "  kasir-down    matikan semua"
echo "  kasir-status  cek status"
echo "  kasir-log     lihat log (kasir-log -f untuk live)"
echo ""
echo "UJI SEKARANG:  kasir-up   lalu   kasir-status"
echo "===================================================="