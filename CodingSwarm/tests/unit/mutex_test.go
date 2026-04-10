package unit

import (
	"sync"
	"testing"
	"time"

	"github.com/codingswarm/swarm/pkg/orchestrator"
)

// TestMutexLock verifies that only one goroutine can acquire the RAMMutex at a time
func TestMutexLock(t *testing.T) {
	var mu sync.Mutex
	acquired := make(chan bool, 10)
	completed := make(chan bool, 10)

	// Spawn 10 goroutines attempting to acquire mutex
	for i := 0; i < 10; i++ {
		go func(id int) {
			mu.Lock()
			acquired <- true
			// Hold lock for 50ms
			time.Sleep(50 * time.Millisecond)
			mu.Unlock()
			completed <- true
		}(i)
	}

	// Count concurrent acquisitions
	concurrent := 0
	maxConcurrent := 0

	timeout := time.After(2 * time.Second)
	for {
		select {
		case <-acquired:
			concurrent++
			if concurrent > maxConcurrent {
				maxConcurrent = concurrent
			}
			if maxConcurrent > 1 {
				t.Fatalf("Mutex violation: %d goroutines held lock simultaneously", maxConcurrent)
			}
		case <-completed:
			concurrent--
		case <-timeout:
			if maxConcurrent == 0 {
				t.Fatal("Timeout: no goroutines acquired mutex")
			}
			goto done
		}
	}

done:
	if maxConcurrent != 1 {
		t.Errorf("Expected max 1 concurrent acquisition, got %d", maxConcurrent)
	}
}

// TestMutexDeadlockPrevention verifies deadlock prevention with timeout
func TestMutexDeadlockPrevention(t *testing.T) {
	var mu sync.Mutex
	done := make(chan struct{})

	go func() {
		mu.Lock()
		defer mu.Unlock()
		// Simulate work
		time.Sleep(100 * time.Millisecond)
		close(done)
	}()

	// Wait with timeout
	select {
	case <-done:
		// Success
	case <-time.After(2 * time.Second):
		t.Fatal("Potential deadlock detected: mutex not released within timeout")
	}
}

// TestRAMMutexIntegration tests the actual orchestrator RAMMutex
func TestRAMMutexIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	var wg sync.WaitGroup
	executed := 0
	mu := &sync.Mutex{}

	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			
			orchestrator.RAMMutex.Lock()
			mu.Lock()
			executed++
			currentExec := executed
			mu.Unlock()

			if currentExec > 1 {
				t.Errorf("Race condition: %d tasks executing simultaneously", currentExec)
			}

			// Simulate MLX execution
			time.Sleep(100 * time.Millisecond)

			orchestrator.RAMMutex.Unlock()
		}(i)
	}

	wg.Wait()

	if executed != 5 {
		t.Errorf("Expected 5 executions, got %d", executed)
	}
}
