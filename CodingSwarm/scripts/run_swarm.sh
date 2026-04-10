#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(dirname "$SCRIPT_DIR")"

cd "$ROOT_DIR"

echo "🐝 CodingSwarm Orchestrator v1.0"
echo "================================="

# Check if binary exists
if [ ! -f "bin/swarm" ]; then
    echo "❌ Binary not found. Run: ./scripts/bootstrap_all.sh"
    exit 1
fi

# Load environment
if [ -f ".env" ]; then
    export $(grep -v '^#' .env | xargs)
fi

# Set defaults
export MODEL_DIR="${MODEL_DIR:-./models}"
export WORKSPACE_DIR="${WORKSPACE_DIR:-./workspace}"
export SNAPSHOT_DIR="${SNAPSHOT_DIR:-./snapshots}"
export SKILLS_DIR="${SKILLS_DIR:-./skills}"
export MEMORY_DIR="${MEMORY_DIR:-./memory}"
export LOGS_DIR="${LOGS_DIR:-./logs}"

# Create directories
mkdir -p "$MODEL_DIR" "$WORKSPACE_DIR" "$SNAPSHOT_DIR" "$SKILLS_DIR" "$MEMORY_DIR" "$LOGS_DIR"

echo "✅ Directories verified"
echo "📁 Workspace: $WORKSPACE_DIR"
echo "🧠 Models: $MODEL_DIR"
echo "📚 Skills: $SKILLS_DIR"
echo ""

# Start orchestrator
echo "🚀 Starting orchestrator..."
exec ./bin/swarm
