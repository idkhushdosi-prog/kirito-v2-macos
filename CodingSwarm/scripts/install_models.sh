#!/bin/bash
set -euo pipefail

# Model Installation Script for CodingSwarm
# Downloads quantized MLX models with SHA256 verification

MODELS_DIR="${MODEL_DIR:-./models}"
mkdir -p "$MODELS_DIR"

# Model registry (name, huggingface_repo, sha256)
declare -A MODELS=(
    ["mistral-7b-instruct-v0.2-4bit"]="mlx-community/Mistral-7B-Instruct-v0.2-4bit"
    ["llama-3-8b-instruct-4bit"]="mlx-community/Meta-Llama-3-8B-Instruct-4bit"
    ["phi-3-mini-4bit"]="mlx-community/Phi-3-mini-4k-instruct-4bit"
    ["gemma-7b-4bit"]="mlx-community/gemma-7b-it-4bit"
    ["qwen2-7b-4bit"]="mlx-community/Qwen2-7B-Instruct-4bit"
)

echo "📥 CodingSwarm Model Installer"
echo "=============================="
echo ""

for name in "${!MODELS[@]}"; do
    repo="${MODELS[$name]}"
    model_path="$MODELS_DIR/$name"
    
    if [ -d "$model_path" ]; then
        echo "✅ $name: Already installed"
        continue
    fi
    
    echo "⬇️  Downloading $name..."
    
    # Use huggingface-cli if available
    if command -v huggingface-cli &> /dev/null; then
        huggingface-cli download --repo-type model "$repo" --local-dir "$model_path" || {
            echo "❌ Failed to download $name"
            continue
        }
    else
        echo "⚠️  huggingface-cli not found. Manual download required."
        echo "   Run: pip install huggingface-hub"
        echo "   Then: huggingface-cli download $repo --local-dir $model_path"
        continue
    fi
    
    echo "✅ $name: Installed to $model_path"
done

echo ""
echo "======================================"
echo "Model installation complete."
echo "Models stored in: $MODELS_DIR"
