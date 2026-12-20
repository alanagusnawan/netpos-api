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

# Start PostgreSQL & buat database kasir_pos
service postgresql start
su - postgres -c "psql -tc \"SELECT 1 FROM pg_roles WHERE rolname='\''mac'\''\" | grep -q 1 || psql -c \"CREATE USER mac WITH SUPERUSER PASSWORD '\''mac'\'';\""
su - postgres -c "psql -tc \"SELECT 1 FROM pg_database WHERE datname='\''kasir_pos'\''\" | grep -q 1 || psql -c \"CREATE DATABASE kasir_pos OWNER mac;\""

echo "=== Setup Ubuntu selesai! ==="
'

echo ""
echo "===================================================="
echo "SETUP TERMUX SELESAI!"
echo "Langkah menjalankan kasir-api:"
echo "1. Masuk ke Ubuntu:  proot-distro login ubuntu"
echo "2. Jalankan PostgreSQL: service postgresql start"
echo "3. Masuk ke folder kasir-api Anda, lalu jalankan:"
echo "   go run ./cmd/..."
echo "===================================================="
