#!/usr/bin/env bash
set -euo pipefail

MODE="desktop"
TARGET_DIR="${HOME}/KasirPOS"

for arg in "$@"; do
  case "$arg" in
    --server) MODE="server" ;;
    --dir=*) TARGET_DIR="${arg#*=}" ;;
  esac
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
OS="$(uname -s)"

echo "==> Installing KasirPOS (${MODE} mode) to ${TARGET_DIR} on ${OS}..."

# 1. Install dependencies
if [[ "${OS}" == "Darwin" ]]; then
  if command -v brew >/dev/null 2>&1; then
    brew list postgresql@15 >/dev/null 2>&1 || brew install postgresql@15
    brew services start postgresql@15 || true
    brew list onnxruntime >/dev/null 2>&1 || brew install onnxruntime
    brew list tesseract >/dev/null 2>&1 || brew install tesseract
  fi
elif [[ "${OS}" == "Linux" ]]; then
  if command -v apt-get >/dev/null 2>&1; then
    sudo apt-get update -y
    sudo apt-get install -y postgresql postgresql-contrib tesseract-ocr curl
    sudo systemctl enable --now postgresql || true
  fi
fi

# 2. Setup database & migrations
if command -v psql >/dev/null 2>&1; then
  psql -d postgres -tc "SELECT 1 FROM pg_database WHERE datname='kasir_pos'" | grep -q 1 || createdb kasir_pos || true
  psql -d kasir_pos -c "CREATE EXTENSION IF NOT EXISTS vector;" || true
  if [[ -d "${ROOT_DIR}/migrations" ]]; then
    for f in "${ROOT_DIR}/migrations"/*.up.sql; do
      psql -d kasir_pos -v ON_ERROR_STOP=0 -f "$f" >/dev/null 2>&1 || true
    done
  fi
fi

# 3. Copy bundle to target directory
mkdir -p "${TARGET_DIR}/bin" "${TARGET_DIR}/models" "${TARGET_DIR}/logs" "${TARGET_DIR}/migrations"
cp -f "${ROOT_DIR}/bin/kasir-api" "${TARGET_DIR}/bin/kasir-api"
chmod +x "${TARGET_DIR}/bin/kasir-api"
if [[ -f "${ROOT_DIR}/bin/kasir-tray" ]]; then
  cp -f "${ROOT_DIR}/bin/kasir-tray" "${TARGET_DIR}/bin/kasir-tray"
  chmod +x "${TARGET_DIR}/bin/kasir-tray"
fi
if [[ -f "${ROOT_DIR}/models/mobilenetv3.onnx" ]]; then
  cp -f "${ROOT_DIR}/models/mobilenetv3.onnx" "${TARGET_DIR}/models/mobilenetv3.onnx"
fi
if [[ ! -f "${TARGET_DIR}/.env" && -f "${ROOT_DIR}/.env" ]]; then
  cp -f "${ROOT_DIR}/.env" "${TARGET_DIR}/.env"
fi
cp -rf "${ROOT_DIR}/migrations/"* "${TARGET_DIR}/migrations/" 2>/dev/null || true

# 4. Configure auto-start
if [[ "${OS}" == "Darwin" ]]; then
  PLIST_DIR="${HOME}/Library/LaunchAgents"
  mkdir -p "${PLIST_DIR}"
  if [[ "${MODE}" == "server" ]]; then
    PLIST="${PLIST_DIR}/com.netpos.kasir-api.plist"
    EXEC_BIN="${TARGET_DIR}/bin/kasir-api"
    LABEL="com.netpos.kasir-api"
  else
    PLIST="${PLIST_DIR}/com.netpos.kasir-tray.plist"
    EXEC_BIN="${TARGET_DIR}/bin/kasir-tray"
    LABEL="com.netpos.kasir-tray"
  fi
  cat > "${PLIST}" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>${LABEL}</string>
  <key>ProgramArguments</key><array><string>${EXEC_BIN}</string></array>
  <key>WorkingDirectory</key><string>${TARGET_DIR}</string>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>${TARGET_DIR}/logs/kasir-api.log</string>
  <key>StandardErrorPath</key><string>${TARGET_DIR}/logs/kasir-api.log</string>
</dict>
</plist>
EOF
  launchctl unload "${PLIST}" 2>/dev/null || true
  launchctl load "${PLIST}" 2>/dev/null || true
elif [[ "${OS}" == "Linux" ]]; then
  if [[ "${MODE}" == "server" ]]; then
    sudo tee /etc/systemd/system/kasir-api.service >/dev/null <<EOF
[Unit]
Description=KasirPOS API Server
After=network.target postgresql.service

[Service]
Type=simple
WorkingDirectory=${TARGET_DIR}
ExecStart=${TARGET_DIR}/bin/kasir-api
Restart=always

[Install]
WantedBy=multi-user.target
EOF
    sudo systemctl daemon-reload
    sudo systemctl enable --now kasir-api
  else
    mkdir -p "${HOME}/.config/autostart"
    cat > "${HOME}/.config/autostart/kasir-tray.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=KasirPOS Tray
Exec=${TARGET_DIR}/bin/kasir-tray
X-GNOME-Autostart-enabled=true
EOF
    nohup "${TARGET_DIR}/bin/kasir-tray" >/dev/null 2>&1 &
  fi
fi

echo "==> KasirPOS installed successfully at ${TARGET_DIR} (${MODE} mode)!"
