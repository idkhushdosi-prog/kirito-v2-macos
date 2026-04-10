package stress

import (
"context"
"fmt"
"os/exec"
"strings"
"sync"
"testing"
"time"

"github.com/codingswarm/swarm/pkg/orchestrator"
)

// TestRapidFire tests queuing 50 tasks in 10 seconds
func TestRapidFire(t *testing.T) {
ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
defer cancel()

orch, err := orchestrator.NewOrchestrator()
if err != nil {
t.Fatalf("Failed to create orchestrator: %v", err)
}
defer orch.Shutdown()

taskCount := 50
submitDuration := 10 * time.Second
var wg sync.WaitGroup
errors := make(chan error, taskCount)
submitted := make(chan int, taskCount)

startTime := time.Now()

// Submit all tasks rapidly
for i := 0; i < taskCount; i++ {
wg.Add(1)
go func(idx int) {
defer wg.Done()
task := orchestrator.Task{
ID:          fmt.Sprintf("rapid-fire-%d", idx),
Description: fmt.Sprintf("Rapid fire task %d", idx),
Priority:    idx,
}

if err := orch.SubmitTask(ctx, task); err != nil {
errors <- err
} else {
submitted <- idx
}
}(i)
}

wg.Wait()
close(errors)
close(submitted)

totalSubmitTime := time.Since(startTime)

// Verify submission rate
if totalSubmitTime > submitDuration {
t.Errorf("Task submission took %v, exceeded %v limit", totalSubmitTime, submitDuration)
}

t.Logf("Submitted %d tasks in %v (%.2f tasks/sec)", 
taskCount, totalSubmitTime, float64(taskCount)/totalSubmitTime.Seconds())

// Check for errors
errorCount := 0
for err := range errors {
t.Errorf("Submission error: %v", err)
errorCount++
}

if errorCount > 0 {
t.Errorf("Total submission errors: %d/%d", errorCount, taskCount)
}

// Wait for all tasks to complete
time.Sleep(5 * time.Second)

// Verify no zombie processes
zombieCheck := exec.Command("ps", "aux")
output, err := zombieCheck.Output()
if err != nil {
t.Logf("Could not check processes: %v", err)
} else {
lines := strings.Split(string(output), "\n")
mlxCount := 0
for _, line := range lines {
if strings.Contains(line, "mlx_executor") && !strings.Contains(line, "grep") {
mlxCount++
}
}

if mlxCount > 0 {
t.Errorf("Found %d lingering mlx_executor processes", mlxCount)
}
}

// Verify mutex serialization (no OOM)
status := orch.GetStatus()
if status.ActiveTasks > 1 {
t.Errorf("Mutex violation: %d active tasks (should be ≤1)", status.ActiveTasks)
}
}
