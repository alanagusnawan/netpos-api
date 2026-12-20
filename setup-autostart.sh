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
#   APP_CMD="go run ./cmd/api"          (compile tiap start, lambat)
#   APP_CMD="./kasir-api"               (binary hasil: go build -o kasir-api ./cmd/api)
APP_CMD="go run ./cmd/api"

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
APP_CMD="${APP_CMD:-go run ./cmd/api}"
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
PGDATA="$PREFIX/var/lib/postgresql"
if ! pg_ctl -D "$PGDATA" status >/dev/null 2>&1; then
    pg_ctl -D "$PGDATA" -l "$PGDATA/logfile" start >> "$STATE/boot.log" 2>&1 || say "!!! PostgreSQL gagal start, lihat $STATE/boot.log"
fi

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

# Auto git pull & build jika ada pembaruan (aman jika offline)
if [ -d "$APP_DIR_TERMUX/.git" ]; then
    say ">>> Mengecek pembaruan git..."
    if (cd "$APP_DIR_TERMUX" && git fetch -q 2>/dev/null); then
        LOCAL_REV=$(git -C "$APP_DIR_TERMUX" rev-parse HEAD 2>/dev/null)
        REMOTE_REV=$(git -C "$APP_DIR_TERMUX" rev-parse @{u} 2>/dev/null || echo "$LOCAL_REV")
        if [ "$LOCAL_REV" != "$REMOTE_REV" ]; then
            say ">>> Pembaruan ditemukan! Menarik & build ulang..."
            (cd "$APP_DIR_TERMUX" && git reset --hard @{u}) && kasir-build || say "!!! Gagal update, menjalankan versi sebelumnya."
        fi
    else
        say ">>> Lewati cek update (offline/tidak ada koneksi)."
    fi
fi

say ">>> Menjalankan kasir-api di Ubuntu..."
echo "=== $(date '+%F %T') start kasir-api ($INSIDE_DIR) ===" > "$LOG"

# proot harus tetap hidup selama app jalan, jadi dijalankan di background
# dari Termux. Argumen: $0=folder, $1=APP_ENV, $2=APP_CMD
nohup proot-distro login ubuntu "${BIND_ARGS[@]}" -- bash -c '
export PATH=$PATH:/usr/local/go/bin
export LD_LIBRARY_PATH="/usr/local/lib:${LD_LIBRARY_PATH:-}"
cd "$0" || { echo "Folder $0 tidak ada"; exit 1; }
eval "$1"
eval "exec $2"
' "$INSIDE_DIR" "$APP_ENV" "$APP_CMD" >> "$LOG" 2>&1 &
echo $! > "$PIDF"

sleep 4
if kill -0 "$(cat "$PIDF")" 2>/dev/null; then
    say "    kasir-api berjalan (PID $(cat "$PIDF")) ✓"
    PORT="${APP_PORT:-8080}"
    WIFI_IP=$(ip route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src") print $(i+1)}' | head -n1)
    [ -z "$WIFI_IP" ] && WIFI_IP=$(ip -4 addr show wlan0 2>/dev/null | awk '/inet / {print $2}' | cut -d/ -f1 | head -n1)
    say "    Local URL : http://127.0.0.1:$PORT"
    [ -n "$WIFI_IP" ] && say "    Wi-Fi URL : http://$WIFI_IP:$PORT"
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
if pg_ctl -D "$PREFIX/var/lib/postgresql" status >/dev/null 2>&1; then
    pg_ctl -D "$PREFIX/var/lib/postgresql" stop >/dev/null 2>&1 || true
fi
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
# ---- kasir-restart ----
cat > "$PREFIX/bin/kasir-restart" << 'RSTEOF'
#!/data/data/com.termux/files/usr/bin/bash
kasir-down
sleep 1
kasir-up
RSTEOF
chmod +x "$PREFIX/bin/kasir-restart"

# ---- kasir-build ----
cat > "$PREFIX/bin/kasir-build" << 'BLDEOF'
#!/data/data/com.termux/files/usr/bin/bash
set -e
CONF="$HOME/.kasir/autostart.conf"
[ -f "$CONF" ] && . "$CONF"
APP_DIR="${APP_DIR_TERMUX:-$HOME/kasir-api}"
if [ ! -d "$APP_DIR" ]; then
    echo "Folder project tidak ditemukan: $APP_DIR"
    exit 1
fi
echo ">>> Building binary kasir-api di Ubuntu..."
proot-distro login ubuntu --bind "$APP_DIR:/workspace/app" -- bash -c '
export PATH=$PATH:/usr/local/go/bin
export LD_LIBRARY_PATH="/usr/local/lib:${LD_LIBRARY_PATH:-}"
cd /workspace/app
go build -o kasir-api ./cmd/api
'
echo ">>> Build selesai: $APP_DIR/kasir-api"
if [ -f "$CONF" ]; then
    sed -i 's|^APP_CMD=.*|APP_CMD="./kasir-api"|' "$CONF"
    echo ">>> APP_CMD otomatis diubah ke ./kasir-api"
fi
BLDEOF
chmod +x "$PREFIX/bin/kasir-build"

# ---- kasir-health ----
cat > "$PREFIX/bin/kasir-health" << 'HLTEOF'
#!/data/data/com.termux/files/usr/bin/bash
PORT="${APP_PORT:-8080}"
IP=$(ip route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src") print $(i+1)}' | head -n1)
[ -z "$IP" ] && IP=$(ip -4 addr show wlan0 2>/dev/null | awk '/inet / {print $2}' | cut -d/ -f1 | head -n1)
echo ">>> Local URL : http://127.0.0.1:$PORT"
[ -n "$IP" ] && echo ">>> Wi-Fi URL : http://$IP:$PORT"
if curl -fsS "http://127.0.0.1:$PORT/health" >/dev/null 2>&1; then
    echo ">>> Status    : HEALTHY (HTTP 200)"
else
    echo ">>> Status    : TIDAK MERESPONS di port $PORT (cek kasir-status / kasir-log)"
fi
HLTEOF
chmod +x "$PREFIX/bin/kasir-health"

# ---- kasir-update ----
cat > "$PREFIX/bin/kasir-update" << 'UPDEOF'
#!/data/data/com.termux/files/usr/bin/bash
set -e
CONF="$HOME/.kasir/autostart.conf"
[ -f "$CONF" ] && . "$CONF"
APP_DIR="${APP_DIR_TERMUX:-$HOME/kasir-api}"

if [ ! -d "$APP_DIR/.git" ]; then
    echo ">>> Bukan repository git: $APP_DIR"
    exit 1
fi

cd "$APP_DIR"
echo ">>> Mengecek pembaruan git..."
git fetch -q
LOCAL=$(git rev-parse HEAD)
REMOTE=$(git rev-parse @{u} 2>/dev/null || echo "$LOCAL")

if [ "$LOCAL" = "$REMOTE" ]; then
    echo ">>> Sudah versi terbaru, tidak perlu build."
    exit 0
fi

echo ">>> Pembaruan ditemukan! Melakukan update dari remote..."
git reset --hard @{u}
[ -f "$APP_DIR/setup-autostart.sh" ] && chmod +x "$APP_DIR/setup-autostart.sh" && "$APP_DIR/setup-autostart.sh" >/dev/null
kasir-build
kasir-restart
echo ">>> Update & restart selesai!"
UPDEOF
chmod +x "$PREFIX/bin/kasir-update"

# ---- kasir (Menu Utama Interaktif) ----
cat > "$PREFIX/bin/kasir" << 'MENUEOF'
#!/data/data/com.termux/files/usr/bin/bash
CYAN="\033[36m"; GREEN="\033[32m"; YELLOW="\033[33m"; BOLD="\033[1m"; DIM="\033[2m"; RESET="\033[0m"

while true; do
    echo -e "\n${CYAN}${BOLD}┌──────────────────────────────────────────┐${RESET}"
    echo -e "${CYAN}${BOLD}│         NetPOS • Kasir API Menu          │${RESET}"
    echo -e "${CYAN}${BOLD}└──────────────────────────────────────────┘${RESET}"
    echo -e "  ${GREEN}1)${RESET} Start Server       ${DIM}(kasir-up)${RESET}"
    echo -e "  ${GREEN}2)${RESET} Stop Server        ${DIM}(kasir-down)${RESET}"
    echo -e "  ${GREEN}3)${RESET} Restart Server     ${DIM}(kasir-restart)${RESET}"
    echo -e "  ${GREEN}4)${RESET} Cek Status         ${DIM}(kasir-status)${RESET}"
    echo -e "  ${GREEN}5)${RESET} Cek Health & IP    ${DIM}(kasir-health)${RESET}"
    echo -e "  ${GREEN}6)${RESET} Build Binary       ${DIM}(kasir-build)${RESET}"
    echo -e "  ${GREEN}7)${RESET} Update Git & Build ${DIM}(kasir-update)${RESET}"
    echo -e "  ${GREEN}8)${RESET} Lihat Log Live     ${DIM}(kasir-log -f)${RESET}"
    echo -e "  ${GREEN}9)${RESET} Edit .env          ${DIM}(nano .env)${RESET}"
    echo -e "  ${YELLOW}0)${RESET} Keluar"
    echo ""
    read -rp "Pilih menu [0-9]: " choice
    case "$choice" in
        1) kasir-up ;;
        2) kasir-down ;;
        3) kasir-restart ;;
        4) kasir-status ;;
        5) kasir-health ;;
        6) kasir-build ;;
        7) kasir-update ;;
        8) kasir-log -f ;;
        9) CONF="$HOME/.kasir/autostart.conf"; [ -f "$CONF" ] && . "$CONF"; nano "${APP_DIR_TERMUX:-$HOME/kasir-api}/.env" ;;
        0) echo "Sampai jumpa!"; exit 0 ;;
        *) echo "Pilihan tidak valid." ;;
    esac
done
MENUEOF
chmod +x "$PREFIX/bin/kasir"

echo "PERINTAH:"
echo "  kasir          buka Menu Utama interaktif"
echo "  kasir-up       nyalakan semua"
echo "  kasir-down     matikan semua"
echo "  kasir-restart  restart semua"
echo "  kasir-status   cek status proses"
echo "  kasir-health   cek endpoint /health & IP Wi-Fi"
echo "  kasir-build    compile binary agar startup instan"
echo "  kasir-update   auto git pull + build + restart jika ada update"
echo "  kasir-log      lihat log (kasir-log -f untuk live)"
echo ""
echo "UJI SEKARANG:  kasir-up   lalu   kasir-status"
echo "===================================================="