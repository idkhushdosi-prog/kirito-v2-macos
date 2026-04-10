package stress

import (
"context"
"fmt"
"sync"
"testing"
"time"

"github.com/codingswarm/swarm/pkg/orchestrator"
)

// TestThermalThrottle verifies the 2500ms thermal sleep between executions
func TestThermalThrottle(t *testing.T) {
ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
defer cancel()

orch, err := orchestrator.NewOrchestrator()
if err != nil {
t.Fatalf("Failed to create orchestrator: %v", err)
}
defer orch.Shutdown()

taskCount := 20
executionTimes := make([]time.Time, taskCount)
timeMu := sync.Mutex{}
var wg sync.WaitGroup

for i := 0; i < taskCount; i++ {
wg.Add(1)
go func(idx int) {
defer wg.Done()
task := orchestrator.Task{
ID:          fmt.Sprintf("thermal-test-%d", idx),
Description: "Thermal throttle test task",
}

startTime := time.Now()
_ = orch.SubmitTask(ctx, task)

timeMu.Lock()
executionTimes[idx] = startTime
timeMu.Unlock()
}(i)
}

wg.Wait()

// Verify thermal throttling deltas
expectedDelta := 2500 * time.Millisecond
maxVariance := 50 * time.Millisecond

violations := 0
for i := 1; i < taskCount; i++ {
if executionTimes[i].IsZero() || executionTimes[i-1].IsZero() {
continue
}

delta := executionTimes[i].Sub(executionTimes[i-1])
expectedMin := expectedDelta - maxVariance
expectedMax := expectedDelta + maxVariance

if delta < expectedMin || delta > expectedMax {
violations++
t.Logf("Throttle violation at task %d: delta=%v (expected %v ± %v)", 
i, delta, expectedDelta, maxVariance)
}
}

if violations > taskCount/5 {
t.Errorf("Too many thermal throttle violations: %d/%d", violations, taskCount)
}
}
