#!/bin/bash
set -euo pipefail

# Docker Sandbox Runner for CodingSwarm
# Usage: ./run_sandbox.sh <script_path> <workspace_path>

SCRIPT_PATH="${1:-}"
WORKSPACE_PATH="${2:-$(pwd)/workspace}"

if [ -z "$SCRIPT_PATH" ]; then
    echo "Usage: $0 <script_path> [workspace_path]"
    exit 1
fi

if [ ! -f "$SCRIPT_PATH" ]; then
    echo "Error: Script not found: $SCRIPT_PATH"
    exit 1
fi

SANDBOX_IMAGE="swarm-sandbox:latest"

# Check if image exists, build if not
if ! docker images "$SANDBOX_IMAGE" --format '{{.Repository}}' | grep -q "$SANDBOX_IMAGE"; then
    echo "Building sandbox image..."
    docker build -t "$SANDBOX_IMAGE" -f scripts/sandbox/Dockerfile .
fi

echo "🔒 Running in isolated sandbox..."
echo "   Network: none"
echo "   RootFS: read-only"
echo "   Memory: 256MB"
echo ""

docker run --rm \
    --network=none \
    --read-only \
    --memory=256m \
    --memory-swap=256m \
    --cpu-shares=512 \
    --tmpfs /tmp:rw,noexec,nosuid,size=128m \
    -v "$WORKSPACE_PATH:/tmp/work:ro" \
    -v "$SCRIPT_PATH:/tmp/run_task.sh:ro" \
    "$SANDBOX_IMAGE" \
    bash /tmp/run_task.sh
