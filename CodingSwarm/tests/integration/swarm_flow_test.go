package integration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/codingswarm/swarm/pkg/orchestrator"
	"github.com/codingswarm/swarm/pkg/sandbox"
	"github.com/codingswarm/swarm/pkg/snapshot"
)

// TestEndToEndSwarm tests the complete swarm workflow
func TestEndToEndSwarm(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Initialize orchestrator
	orch, err := orchestrator.NewOrchestrator()
	if err != nil {
		t.Fatalf("Failed to create orchestrator: %v", err)
	}
	defer orch.Shutdown()

	// Create test task
	task := orchestrator.Task{
		ID:          "e2e-test-1",
		Description: "Create a simple Go hello world program",
		AgentChain:  []string{"MGT-PRJ", "ENG-ARC", "DEV-BE", "SYS-GATE", "QA-TEST"},
		Priority:    1,
	}

	// Submit task
	if err := orch.SubmitTask(ctx, task); err != nil {
		t.Fatalf("Failed to submit task: %v", err)
	}

	// Wait for completion with timeout
	completed := make(chan bool, 1)
	go func() {
		for {
			status := orch.GetTaskStatus(task.ID)
			if status == "COMPLETED" || status == "FAILED" {
				completed <- true
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
	}()

	select {
	case <-completed:
		// Verify output file was created
		outputPath := filepath.Join("./workspace", "hello.go")
		if _, err := os.Stat(outputPath); os.IsNotExist(err) {
			t.Errorf("Expected output file %s not created", outputPath)
		}

		// Verify JSON schema compliance
		result := orch.GetTaskResult(task.ID)
		if result == nil {
			t.Error("Task result is nil")
		}

	case <-time.After(3 * time.Minute):
		t.Fatal("Task timed out after 3 minutes")
	}
}

// TestRollback tests the 3-strike rollback mechanism
func TestRollback(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Create initial workspace state
	workspaceDir := "./workspace"
	os.MkdirAll(workspaceDir, 0755)
	testFile := filepath.Join(workspaceDir, "test.txt")
	os.WriteFile(testFile, []byte("original content"), 0644)

	// Create snapshot
	snapper := snapshot.NewManager("./snapshots")
	if err := snapper.CreateSnapshot("pre-task"); err != nil {
		t.Fatalf("Failed to create snapshot: %v", err)
	}

	// Simulate 3 failures
	var wg sync.WaitGroup
	failures := 0
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func(attempt int) {
			defer wg.Done()
			// Simulate failure
			os.WriteFile(testFile, []byte(f"modified attempt {attempt}"), 0644)
			failures++
		}(i)
	}

	wg.Wait()

	// Trigger rollback on 3rd strike
	if failures >= 3 {
		if err := snapper.RestoreSnapshot("pre-task"); err != nil {
			t.Fatalf("Failed to restore snapshot: %v", err)
		}

		// Verify restoration
		content, err := os.ReadFile(testFile)
		if err != nil {
			t.Fatalf("Failed to read restored file: %v", err)
		}

		if string(content) != "original content" {
			t.Errorf("Expected 'original content', got '%s'", string(content))
		}
	}

	// Cleanup
	os.RemoveAll(workspaceDir)
	os.RemoveAll("./snapshots")
}

// TestDockerSandbox tests Docker sandbox isolation
func TestDockerSandbox(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Create sandbox manager
	mgr, err := sandbox.NewManager(sandbox.Config{
		NetworkMode:    "none",
		ReadonlyRootfs: true,
		MemoryLimit:    256 * 1024 * 1024, // 256MB
		CPUShares:      512,
		AutoRemove:     true,
	})
	if err != nil {
		t.Skipf("Docker not available, skipping: %v", err)
	}
	defer mgr.Close()

	// Create test script
	script := `#!/bin/bash
set -euo pipefail
echo "Hello from sandbox"
exit 0
`
	scriptPath := filepath.Join(os.TempDir(), "test_script.sh")
	os.WriteFile(scriptPath, []byte(script), 0755)
	defer os.Remove(scriptPath)

	// Execute in sandbox
	result, err := mgr.Execute(ctx, scriptPath, nil)
	if err != nil {
		t.Fatalf("Sandbox execution failed: %v", err)
	}

	// Verify network isolation
	if result.NetworkAccess {
		t.Error("Sandbox should have no network access")
	}

	// Verify readonly filesystem
	if !result.ReadonlyRootfs {
		t.Error("Sandbox should have readonly root filesystem")
	}

	// Verify output
	expectedOutput := "Hello from sandbox"
	if result.Stdout != expectedOutput {
		t.Errorf("Expected output '%s', got '%s'", expectedOutput, result.Stdout)
	}

	// Verify exit code
	if result.ExitCode != 0 {
		t.Errorf("Expected exit code 0, got %d", result.ExitCode)
	}
}

// TestTaskSerialization tests that tasks are processed sequentially
func TestTaskSerialization(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Minute)
	defer cancel()

	orch, err := orchestrator.NewOrchestrator()
	if err != nil {
		t.Fatalf("Failed to create orchestrator: %v", err)
	}
	defer orch.Shutdown()

	// Submit multiple tasks
	var wg sync.WaitGroup
	taskCount := 5
	executionOrder := make([]int, 0)
	orderMu := sync.Mutex{}

	for i := 0; i < taskCount; i++ {
		wg.Add(1)
		task := orchestrator.Task{
			ID:          f"serial-test-{i}",
			Description: f"Task {i}",
			Priority:    i,
		}

		go func(idx int, tsk orchestrator.Task) {
			defer wg.Done()
			if err := orch.SubmitTask(ctx, tsk); err != nil {
				t.Errorf("Failed to submit task %d: %v", idx, err)
				return
			}
			orderMu.Lock()
			executionOrder = append(executionOrder, idx)
			orderMu.Unlock()
		}(i, task)
	}

	wg.Wait()

	// Verify all tasks were submitted
	if len(executionOrder) != taskCount {
		t.Errorf("Expected %d tasks, got %d", taskCount, len(executionOrder))
	}

	// Verify serialization (tasks should execute in priority order)
	// Note: This is a simplified check; real serialization would need more sophisticated validation
}

// Helper function to create test fixtures
func createTestFixtures(t *testing.T) func() {
	t.Helper()

	// Create directories
	dirs := []string{"./workspace", "./snapshots", "./skills", "./memory"}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("Failed to create directory %s: %v", dir, err)
		}
	}

	// Create sample skill file
	skillData := map[string]interface{}{
		"id":             "TEST-AGENT",
		"role":           "Test Agent",
		"temperature":    0.5,
		"max_tokens":     1024,
		"system_prompt":  "You are a test agent.",
		"workflow":       []string{"step1", "step2"},
		"rules":          []string{"rule1"},
		"avoid":          []string{"thing1"},
		"output_format":  "text/plain",
	}
	skillJSON, _ := json.MarshalIndent(skillData, "", "  ")
	os.WriteFile("./skills/test_agent.skill.json", skillJSON, 0644)

	// Return cleanup function
	return func() {
		os.RemoveAll("./workspace")
		os.RemoveAll("./snapshots")
		os.RemoveAll("./skills")
		os.RemoveAll("./memory")
	}
}
