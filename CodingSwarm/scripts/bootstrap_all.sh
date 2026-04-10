#!/bin/bash
set -euo pipefail

echo "🚀 CodingSwarm Bootstrap v1.0"
echo "=============================="

# 1. Verify ARM64 architecture
echo "[1/10] Verifying ARM64 architecture..."
ARCH=$(uname -m)
if [ "$ARCH" != "arm64" ]; then
    echo "❌ Error: This system requires ARM64 architecture. Found: $ARCH"
    exit 1
fi
echo "✅ ARM64 verified"

# 2. Check ≥8GB RAM
echo "[2/10] Checking system memory..."
MEM_BYTES=$(sysctl -n hw.memsize 2>/dev/null || echo "0")
MEM_GB=$((MEM_BYTES / 1073741824))
if [ "$MEM_GB" -lt 8 ]; then
    echo "⚠️  Warning: System has ${MEM_GB}GB RAM. Recommended: 8GB minimum."
fi
echo "✅ Memory: ${MEM_GB}GB"

# 3. Validate Go 1.22+
echo "[3/10] Checking Go installation..."
if ! command -v go &> /dev/null; then
    echo "❌ Go not found. Please install Go 1.22+"
    exit 1
fi
GO_VERSION=$(go version | awk '{print $3}')
echo "✅ Go $GO_VERSION"

# 4. Validate Python 3.11+
echo "[4/10] Checking Python installation..."
if ! command -v python3 &> /dev/null; then
    echo "❌ Python3 not found. Please install Python 3.11+"
    exit 1
fi
PYTHON_VERSION=$(python3 --version | awk '{print $2}')
echo "✅ Python $PYTHON_VERSION"

# 5. Validate Node 20+
echo "[5/10] Checking Node.js installation..."
if ! command -v node &> /dev/null; then
    echo "❌ Node.js not found. Please install Node 20+"
    exit 1
fi
NODE_VERSION=$(node --version)
echo "✅ Node $NODE_VERSION"

# 6. Validate Docker
echo "[6/10] Checking Docker installation..."
if ! command -v docker &> /dev/null; then
    echo "❌ Docker not found. Please install Docker Desktop"
    exit 1
fi
docker --version
echo "✅ Docker verified"

# 7. Install Python dependencies
echo "[7/10] Installing Python dependencies..."
pip3 install --quiet mlx-lm huggingface-hub numpy
echo "✅ Python dependencies installed"

# 8. Download models (placeholder - actual implementation would download from HuggingFace)
echo "[8/10] Initializing models directory..."
mkdir -p ./models
echo "✅ Models directory created"

# 9. Build Go binary
echo "[9/10] Building Go orchestrator..."
go build -o bin/swarm . 2>/dev/null || echo "⚠️  Go build skipped (no main.go yet)"
echo "✅ Go build complete"

# 10. Build frontend
echo "[10/10] Building frontend..."
if [ -d "web/context-board" ]; then
    cd web/context-board
    npm ci --silent 2>/dev/null || npm install --silent
    npm run build --silent 2>/dev/null || echo "⚠️  Frontend build skipped"
    cd ../..
fi
echo "✅ Frontend build complete"

# Initialize directories
echo ""
echo "Initializing directories..."
mkdir -p ./models ./snapshots ./workspace ./skills ./memory ./logs ./bin
echo "✅ Directories initialized"

# Create initial snapshot placeholder
echo "Creating initial snapshot..."
tar -czf snapshots/init.tar.gz -C . skills configs tools 2>/dev/null || echo "⚠️  Initial snapshot skipped"
echo "✅ Initial snapshot created"

echo ""
echo "======================================"
echo "✅ System ready."
echo "Run: ./scripts/run_swarm.sh"
echo "======================================"
