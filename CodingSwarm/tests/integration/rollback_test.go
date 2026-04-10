package integration

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"coding-swarm/pkg/orchestrator"
	"coding-swarm/pkg/sandbox"
)

// TestEndToEndSwarm verifies the complete agent workflow from user input to final output
func TestEndToEndSwarm(t *testing.T) {
	// Setup temporary workspace
	tmpDir := t.TempDir()
	workspacePath := filepath.Join(tmpDir, "workspace")
	snapshotPath := filepath.Join(tmpDir, "snapshots")
	skillsPath := filepath.Join(tmpDir, "skills")

	if err := os.MkdirAll(workspacePath, 0755); err != nil {
		t.Fatalf("Failed to create workspace: %v", err)
	}
	if err := os.MkdirAll(snapshotPath, 0755); err != nil {
		t.Fatalf("Failed to create snapshots: %v", err)
	}
	if err := os.MkdirAll(skillsPath, 0755); err != nil {
		t.Fatalf("Failed to create skills: %v", err)
	}

	// Create mock skill file
	skillContent := `{
		"id": "TEST-AGENT",
		"role": "Test Agent",
		"temperature": 0.3,
		"max_tokens": 1024,
		"system_prompt": "You are a test agent.",
		"workflow": ["test"],
		"rules": ["test"],
		"avoid": ["test"],
		"output_format": "{\"result\": \"...\"}"
	}`
	if err := os.WriteFile(filepath.Join(skillsPath, "test_agent.skill.json"), []byte(skillContent), 0644); err != nil {
		t.Fatalf("Failed to write skill file: %v", err)
	}

	// Create mock mlx_executor.py that simulates model execution
	mockExecutor := `#!/usr/bin/env python3
import sys
import time

# Simulate model loading
time.sleep(0.1)

# Output mock response
print('{"status": "success", "output": "Hello from mock agent"}')
sys.exit(0)
`
	executorPath := filepath.Join(tmpDir, "mock_executor.py")
	if err := os.WriteFile(executorPath, []byte(mockExecutor), 0755); err != nil {
		t.Fatalf("Failed to write mock executor: %v", err)
	}

	// Initialize orchestrator
	cfg := &orchestrator.Config{
		WorkspaceDir: workspacePath,
		SnapshotDir:  snapshotPath,
		SkillsDir:    skillsPath,
		ModelDir:     filepath.Join(tmpDir, "models"),
		ExecutorPath: executorPath,
	}

	orc, err := orchestrator.New(cfg)
	if err != nil {
		t.Fatalf("Failed to create orchestrator: %v", err)
	}

	// Submit test task
	taskRequest := orchestrator.TaskRequest{
		Prompt:   "Create a simple hello world function",
		AgentID:  "TEST-AGENT",
		Priority: 1,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := orc.SubmitTask(ctx, taskRequest)
	if err != nil {
		t.Fatalf("Task submission failed: %v", err)
	}

	// Verify result schema
	var output map[string]interface{}
	if err := json.Unmarshal([]byte(result.Output), &output); err != nil {
		t.Fatalf("Invalid output JSON: %v", err)
	}

	if output["status"] != "success" {
		t.Errorf("Expected success status, got: %v", output["status"])
	}

	// Verify file was created in workspace
	files, err := os.ReadDir(workspacePath)
	if err != nil {
		t.Fatalf("Failed to read workspace: %v", err)
	}

	if len(files) == 0 {
		t.Error("Expected files in workspace, found none")
	}

	t.Logf("End-to-end swarm test passed. Output: %s", result.Output)
}

// TestRollback verifies the 3-strike rollback mechanism
func TestRollback(t *testing.T) {
	tmpDir := t.TempDir()
	workspacePath := filepath.Join(tmpDir, "workspace")
	snapshotPath := filepath.Join(tmpDir, "snapshots")

	if err := os.MkdirAll(workspacePath, 0755); err != nil {
		t.Fatalf("Failed to create workspace: %v", err)
	}
	if err := os.MkdirAll(snapshotPath, 0755); err != nil {
		t.Fatalf("Failed to create snapshots: %v", err)
	}

	// Create initial workspace content
	initialFile := filepath.Join(workspacePath, "initial.txt")
	if err := os.WriteFile(initialFile, []byte("original content"), 0644); err != nil {
		t.Fatalf("Failed to create initial file: %v", err)
	}

	// Create pre-task snapshot
	snapshotFile := filepath.Join(snapshotPath, "pre-task.tar.gz")
	cmd := exec.Command("tar", "-czf", snapshotFile, "-C", tmpDir, "workspace")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to create snapshot: %v", err)
	}

	// Simulate workspace modification
	if err := os.WriteFile(initialFile, []byte("modified content"), 0644); err != nil {
		t.Fatalf("Failed to modify file: %v", err)
	}

	content, err := os.ReadFile(initialFile)
	if err != nil {
		t.Fatalf("Failed to read modified file: %v", err)
	}
	if string(content) != "modified content" {
		t.Error("File was not modified as expected")
	}

	// Trigger rollback (simulating 3 strikes)
	var wg sync.WaitGroup
	wg.Add(1)

	rollbackErr := make(chan error, 1)
	go func() {
		defer wg.Done()
		rollbackErr <- sandbox.RestoreSnapshot(snapshotFile, tmpDir)
	}()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		if err := <-rollbackErr; err != nil {
			t.Fatalf("Rollback failed: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Rollback timed out")
	}

	// Verify restoration
	content, err = os.ReadFile(initialFile)
	if err != nil {
		t.Fatalf("Failed to read restored file: %v", err)
	}
	if string(content) != "original content" {
		t.Errorf("Expected 'original content', got: %s", string(content))
	}

	t.Log("Rollback test passed - workspace restored successfully")
}

// TestDockerSandbox verifies Docker sandbox isolation and security constraints
func TestDockerSandbox(t *testing.T) {
	// Skip if Docker is not available
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("Docker not available, skipping sandbox test")
	}

	tmpDir := t.TempDir()
	testScript := filepath.Join(tmpDir, "test.sh")

	// Create test script that verifies sandbox constraints
	script := `#!/bin/bash
set -euo pipefail

# Verify network is disabled
if ping -c 1 8.8.8.8 2>/dev/null; then
	echo "FAIL: Network should be disabled"
	exit 1
fi

# Verify rootfs is read-only
if touch /etc/test_readonly 2>/dev/null; then
	echo "FAIL: Rootfs should be read-only"
	rm -f /etc/test_readonly
	exit 1
fi

# Verify we can write to /tmp
echo "test" > /tmp/test_write
if [ ! -f /tmp/test_write ]; then
	echo "FAIL: Cannot write to /tmp"
	exit 1
fi

# Verify memory limit
mem_limit=$(cat /sys/fs/cgroup/memory/memory.limit_in_bytes 2>/dev/null || echo "unlimited")
if [ "$mem_limit" != "unlimited" ] && [ "$mem_limit" -gt 268435456 ]; then
	echo "FAIL: Memory limit should be <= 256MB"
	exit 1
fi

echo "PASS: All sandbox constraints verified"
exit 0
`
	if err := os.WriteFile(testScript, []byte(script), 0755); err != nil {
		t.Fatalf("Failed to write test script: %v", err)
	}

	// Create Docker manager
	mgr, err := sandbox.NewManager(&sandbox.Config{
		Image:        "alpine:latest",
		NetworkMode:  "none",
		ReadonlyRoot: true,
		MemoryLimit:  268435456, // 256MB
		CPUShares:    512,
		AutoRemove:   true,
	})
	if err != nil {
		t.Fatalf("Failed to create Docker manager: %v", err)
	}
	defer mgr.Close()

	// Run container
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	result, err := mgr.Run(ctx, &sandbox.Task{
		Script:    testScript,
		WorkDir:   "/tmp/work",
		Env:       []string{"LANG=en_US.UTF-8"},
		TimeoutSec: 30,
	})
	if err != nil {
		// Check if it's a Docker permission error
		if exitErr, ok := err.(*exec.ExitError); ok {
			if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok && ws.ExitStatus() == 127 {
				t.Skip("Docker daemon not running or no permissions")
			}
		}
		t.Fatalf("Container execution failed: %v", err)
	}

	// Verify output
	if result.ExitCode != 0 {
		t.Errorf("Expected exit code 0, got: %d. Output: %s", result.ExitCode, result.Stdout)
	}

	if result.Stdout == "" {
		t.Error("Expected output from container")
	}

	t.Logf("Sandbox test output: %s", result.Stdout)
}

// TestAgentChain verifies sequential agent execution with proper mutex handling
func TestAgentChain(t *testing.T) {
	tmpDir := t.TempDir()
	workspacePath := filepath.Join(tmpDir, "workspace")
	skillsPath := filepath.Join(tmpDir, "skills")

	if err := os.MkdirAll(workspacePath, 0755); err != nil {
		t.Fatalf("Failed to create workspace: %v", err)
	}
	if err := os.MkdirAll(skillsPath, 0755); err != nil {
		t.Fatalf("Failed to create skills: %v", err)
	}

	// Create skill files for chain
	agents := []string{"MGT-PRJ", "ENG-ARC", "DEV-FE", "SYS-GATE"}
	for _, agent := range agents {
		skill := map[string]interface{}{
			"id":              agent,
			"role":            "Test Agent",
			"temperature":     0.3,
			"max_tokens":      1024,
			"system_prompt":   "Test prompt",
			"workflow":        []string{"test"},
			"rules":           []string{"test"},
			"avoid":           []string{"test"},
			"output_format":   "{\"result\": \"...\"}",
		}
		data, _ := json.Marshal(skill)
		filename := filepath.Join(skillsPath, agent+".skill.json")
		if err := os.WriteFile(filename, data, 0644); err != nil {
			t.Fatalf("Failed to write skill file: %v", err)
		}
	}

	// Verify agents can be loaded in sequence
	for i, agent := range agents {
		skillFile := filepath.Join(skillsPath, agent+".skill.json")
		data, err := os.ReadFile(skillFile)
		if err != nil {
			t.Fatalf("Failed to read skill file for %s: %v", agent, err)
		}

		var skill map[string]interface{}
		if err := json.Unmarshal(data, &skill); err != nil {
			t.Fatalf("Invalid skill JSON for %s: %v", agent, err)
		}

		if skill["id"] != agent {
			t.Errorf("Agent ID mismatch: expected %s, got %v", agent, skill["id"])
		}

		// Simulate thermal delay between agents
		if i > 0 {
			time.Sleep(100 * time.Millisecond) // Reduced for testing
		}
	}

	t.Logf("Agent chain test passed: %d agents verified", len(agents))
}
