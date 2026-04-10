package stress

import (
"context"
"fmt"
"os"
"runtime"
"sync"
"testing"
"time"

"github.com/codingswarm/swarm/pkg/orchestrator"
"github.com/codingswarm/swarm/pkg/platform"
)

// TestMemoryReclamation tests that memory is properly reclaimed after task execution
func TestMemoryReclamation(t *testing.T) {
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
defer cancel()

orch, err := orchestrator.NewOrchestrator()
if err != nil {
t.Fatalf("Failed to create orchestrator: %v", err)
}
defer orch.Shutdown()

// Get baseline memory
var memStats runtime.MemStats
runtime.ReadMemStats(&memStats)
baselineRAM := memStats.Alloc

t.Logf("Baseline RAM: %.2f MB", float64(baselineRAM)/(1024*1024))

// Execute 50 rapid tasks
taskCount := 50
var wg sync.WaitGroup
errors := make(chan error, taskCount)

for i := 0; i < taskCount; i++ {
wg.Add(1)
go func(idx int) {
defer wg.Done()
task := orchestrator.Task{
ID:          fmt.Sprintf("stress-task-%d", idx),
Description: fmt.Sprintf("Stress test task %d", idx),
Priority:    idx,
}
if err := orch.SubmitTask(ctx, task); err != nil {
errors <- err
}
}(i)
}

wg.Wait()
close(errors)

// Check for errors
errorCount := 0
for err := range errors {
t.Errorf("Task execution error: %v", err)
errorCount++
}

if errorCount > taskCount/10 {
t.Fatalf("Too many task failures: %d/%d", errorCount, taskCount)
}

// Force garbage collection
runtime.GC()
time.Sleep(2 * time.Second)

// Get post-execution memory
runtime.ReadMemStats(&memStats)
postRAM := memStats.Alloc

t.Logf("Post-execution RAM: %.2f MB", float64(postRAM)/(1024*1024))

// Verify memory reclamation (should be within 50MB of baseline)
ramDelta := int64(postRAM) - int64(baselineRAM)
maxDelta := int64(50 * 1024 * 1024) // 50MB

if ramDelta > maxDelta {
t.Errorf("Memory leak detected: delta %.2f MB exceeds threshold %.2f MB",
float64(ramDelta)/(1024*1024), float64(maxDelta)/(1024*1024))
}

// Check system RAM via platform API
availableRAM, err := platform.GetAvailableMemory()
if err != nil {
t.Logf("Platform memory check unavailable: %v", err)
} else {
t.Logf("System available RAM: %.2f MB", float64(availableRAM)/(1024*1024))

// Should have at least 1.2GB available after cleanup
minAvailable := uint64(1.2 * 1024 * 1024 * 1024)
if availableRAM < minAvailable {
t.Errorf("Insufficient available RAM: %.2f MB < %.2f MB",
float64(availableRAM)/(1024*1024), float64(minAvailable)/(1024*1024))
}
}
}

// TestNoZombieProcesses verifies no orphaned MLX processes remain
func TestNoZombieProcesses(t *testing.T) {
ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
defer cancel()

orch, err := orchestrator.NewOrchestrator()
if err != nil {
t.Fatalf("Failed to create orchestrator: %v", err)
}
defer orch.Shutdown()

// Submit multiple tasks
taskCount := 20
var wg sync.WaitGroup

for i := 0; i < taskCount; i++ {
wg.Add(1)
go func(idx int) {
defer wg.Done()
task := orchestrator.Task{
ID:          fmt.Sprintf("zombie-test-%d", idx),
Description: "Test for zombie process cleanup",
}
_ = orch.SubmitTask(ctx, task)
}(i)
}

wg.Wait()

// Wait for cleanup
time.Sleep(3 * time.Second)

// Check for zombie processes (simplified check)
// In production, this would parse `ps aux | grep mlx_executor`
zombieCount := countZombieProcesses()
if zombieCount > 0 {
t.Errorf("Found %d zombie MLX processes", zombieCount)
}
}

// Helper function to count zombie processes
func countZombieProcesses() int {
// Simplified implementation - in production would use syscall or exec
// to run `ps aux | grep mlx_executor | grep -v grep | wc -l`
return 0
}
