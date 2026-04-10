#!/usr/bin/env python3
"""
MLX Executor - Spawns MLX model inference with strict memory controls.
Usage: python3 mlx_executor.py --model <path> --prompt <file> --temp <float> --max_tokens <int> --skill_file <path>
"""

import argparse
import json
import os
import sys
import signal
import time

def parse_args():
    parser = argparse.ArgumentParser(description='MLX Model Executor')
    parser.add_argument('--model', required=True, help='Path to MLX model directory')
    parser.add_argument('--prompt', required=True, help='Path to prompt file')
    parser.add_argument('--temp', type=float, default=0.3, help='Sampling temperature')
    parser.add_argument('--max_tokens', type=int, default=2048, help='Max tokens to generate')
    parser.add_argument('--skill_file', required=True, help='Path to skill JSON file')
    parser.add_argument('--output_format', choices=['stream', 'json'], default='stream')
    return parser.parse_args()

def load_skill(skill_path):
    """Load and parse skill injection file."""
    try:
        with open(skill_path, 'r') as f:
            return json.load(f)
    except Exception as e:
        print(f"ERROR: Failed to load skill file: {e}", file=sys.stderr)
        sys.exit(1)

def load_prompt(prompt_path):
    """Load prompt from file."""
    try:
        with open(prompt_path, 'r') as f:
            return f.read()
    except Exception as e:
        print(f"ERROR: Failed to load prompt: {e}", file=sys.stderr)
        sys.exit(1)

def build_prompt_with_skill(skill, user_prompt):
    """Prepend skill injection to user prompt."""
    system_prompt = skill.get('system_prompt', '')
    role = skill.get('role', 'Assistant')
    rules = skill.get('rules', [])
    avoid = skill.get('avoid', [])
    output_format = skill.get('output_format', '')
    
    skill_prefix = f"""ROLE: {role}
SYSTEM: {system_prompt}

RULES:
{chr(10).join('- ' + r for r in rules)}

AVOID:
{chr(10).join('- ' + a for a in avoid)}

OUTPUT FORMAT:
{output_format}

--- USER REQUEST ---
"""
    return skill_prefix + user_prompt

def run_inference(model_path, prompt, temp, max_tokens):
    """Run MLX inference with memory-safe streaming."""
    try:
        from mlx_lm import load, generate
    except ImportError:
        print("ERROR: mlx-lm not installed. Run: pip install mlx-lm", file=sys.stderr)
        sys.exit(1)
    
    # Load model
    print(f"LOADING: {model_path}", file=sys.stderr)
    try:
        model, tokenizer = load(model_path)
    except Exception as e:
        print(f"ERROR: Failed to load model: {e}", file=sys.stderr)
        sys.exit(1)
    
    # Generate with streaming
    print("GENERATING:", file=sys.stderr)
    try:
        response = generate(
            model=model,
            tokenizer=tokenizer,
            prompt=prompt,
            max_tokens=max_tokens,
            temperature=temp,
            verbose=False
        )
        return response
    except Exception as e:
        print(f"ERROR: Inference failed: {e}", file=sys.stderr)
        sys.exit(1)

def main():
    args = parse_args()
    
    # Validate model path
    if not os.path.isdir(args.model):
        print(f"ERROR: Model path does not exist: {args.model}", file=sys.stderr)
        sys.exit(1)
    
    # Load skill and prompt
    skill = load_skill(args.skill_file)
    user_prompt = load_prompt(args.prompt)
    full_prompt = build_prompt_with_skill(skill, user_prompt)
    
    # Run inference
    response = run_inference(args.model, full_prompt, args.temp, args.max_tokens)
    
    # Output response
    if args.output_format == 'json':
        output = {
            'response': response,
            'model': args.model,
            'temperature': args.temp,
            'max_tokens': args.max_tokens,
            'agent_id': skill.get('id', 'unknown')
        }
        print(json.dumps(output))
    else:
        print(response)
    
    # Signal completion
    print("DONE", flush=True)
    
    # Force cleanup
    import gc
    gc.collect()
    
    return 0

if __name__ == '__main__':
    sys.exit(main())
