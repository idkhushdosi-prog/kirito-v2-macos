package orchestrator

import (
"sync"
"syscall"
"time"

"github.com/codingswarm/swarm/pkg/platform"
)

var (
RAMMutex sync.Mutex
pythonPID int
)

// ExecuteWithMutex executes a model inference task with strict memory controls
func ExecuteWithMutex(modelID string, prompt string, skillFile string, outputChan chan<- string) error {
RAMMutex.Lock()
defer func() {
// Force kill Python subprocess and wait for memory reclamation
if pythonPID > 0 {
syscall.Kill(-pythonPID, syscall.SIGKILL)

// Wait for OS to reclaim memory
for i := 0; i < 50; i++ {
ram, _ := platform.GetAvailableMemory()
if ram > uint64(1.2*1024*1024*1024) {
break
}
time.Sleep(100 * time.Millisecond)
}
}

RAMMutex.Unlock()

// Thermal pause - prevent M1 Air heatsink saturation
time.Sleep(2500 * time.Millisecond)
}()

// Execute Python MLX subprocess
return executePythonModel(modelID, prompt, skillFile, outputChan)
}

// SetPythonPID sets the current Python subprocess PID for cleanup
func SetPythonPID(pid int) {
pythonPID = pid
}

// WaitForRAM waits until available RAM exceeds threshold
func WaitForRAM(thresholdGB float64) error {
targetBytes := uint64(thresholdGB * 1024 * 1024 * 1024)

for i := 0; i < 100; i++ {
available, err := platform.GetAvailableMemory()
if err != nil {
continue
}

if available >= targetBytes {
return nil
}

time.Sleep(100 * time.Millisecond)
}

return nil
}
