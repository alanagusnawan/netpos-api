#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

mkdir -p bin/dist

echo "==> Building native ($(uname -s)/$(uname -m))..."
go build -o bin/dist/kasir-api ./cmd/api
go build -o bin/dist/kasir-tray ./cmd/tray

pack_release() {
  local name="$1"
  local api_bin="$2"
  local tray_bin="$3"
  local ext="$4"
  local out="release/${name}"

  rm -rf "${out}"
  mkdir -p "${out}/bin" "${out}/models" "${out}/migrations" "${out}/installer"
  cp -f "${api_bin}" "${out}/bin/kasir-api${ext}"
  if [[ -n "${tray_bin}" && -f "${tray_bin}" ]]; then
    cp -f "${tray_bin}" "${out}/bin/kasir-tray${ext}"
  fi
  cp -f models/mobilenetv3.onnx "${out}/models/" 2>/dev/null || true
  cp -f migrations/*.up.sql "${out}/migrations/" 2>/dev/null || true
  cp -f .env.example "${out}/.env" 2>/dev/null || true
  cp -f installer/install.sh installer/install.ps1 "${out}/installer/"
}

echo "==> Packaging release/ bundle (tanpa source code)..."
OS_NAME="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH_NAME="$(uname -m)"
pack_release "kasirpos-${OS_NAME}-${ARCH_NAME}" "bin/dist/kasir-api" "bin/dist/kasir-tray" ""

echo "==> Done! Release packages ready in release/"
