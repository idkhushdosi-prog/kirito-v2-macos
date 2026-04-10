package pruner

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/process"
)

// MemoryHog represents a process consuming excessive RAM
type MemoryHog struct {
	PID     int32
	Name    string
	MemMB   float64
	CPU     float64
	KillEligible bool
}

// Pruner is a proactive memory management daemon
// It monitors system RAM and aggressively kills non-essential processes
// to ensure the MLX model always has headroom on 8GB systems
type Pruner struct {
	mu              sync.Mutex
	targetFreeRAM   uint64 // Bytes
	lastPruneTime   time.Time
	pruneHistory    []PruneEvent
	whitelistPIDs   map[int32]bool
}

// PruneEvent logs a pruning action for telemetry
type PruneEvent struct {
	Timestamp time.Time
	FreedMB   float64
	ProcessName string
	Reason    string
}

// NewPruner creates a memory watchdog
func NewPruner(targetFreeMB int) *Pruner {
	return &Pruner{
		targetFreeRAM: uint64(targetFreeMB) * 1024 * 1024,
		whitelistPIDs: make(map[int32]bool),
		pruneHistory:  make([]PruneEvent, 0),
	}
}

// Whitelist adds a PID that should never be killed (e.g., main orchestrator)
func (p *Pruner) Whitelist(pid int32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.whitelistPIDs[pid] = true
}

// Monitor runs a background loop to check RAM pressure
// Returns a channel of alerts when action is needed
func (p *Pruner) Monitor(interval time.Duration) <-chan string {
	alerts := make(chan string, 1)

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for range ticker.C {
			freeRAM, err := getFreeRAM()
			if err != nil {
				continue
			}

			if freeRAM < p.targetFreeRAM {
				// Critical: Need to prune immediately
				freed, err := p.ExecutePrune()
				if err == nil {
					select {
					case alerts <- fmt.Sprintf("PRUNED: Freed %.1f MB RAM", freed):
					default:
					}
				}
			}
		}
	}()

	return alerts
}

// ExecutePrune finds the largest non-whitelisted process and kills it
func (p *Pruner) ExecutePrune() (float64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	hogs, err := IdentifyMemoryHogs()
	if err != nil {
		return 0, err
	}

	// Sort by memory usage descending
	sort.Slice(hogs, func(i, j int) bool {
		return hogs[i].MemMB > hogs[j].MemMB
	})

	var freedMB float64
	for _, hog := range hogs {
		if hog.MemMB < 50.0 {
			continue // Not worth killing small processes
		}

		if p.whitelistPIDs[hog.PID] {
			continue
		}

		// Kill it
		proc, err := os.FindProcess(int(hog.PID))
		if err != nil {
			continue
		}

		// SIGKILL
		if err := proc.Kill(); err != nil {
			continue
		}

		freedMB += hog.MemMB
		p.pruneHistory = append(p.pruneHistory, PruneEvent{
			Timestamp:   time.Now(),
			FreedMB:     hog.MemMB,
			ProcessName: hog.Name,
			Reason:      "Low memory pressure",
		})

		// Wait for OS to reclaim
		time.Sleep(200 * time.Millisecond)
		
		// Check if we met target
		freeRAM, _ := getFreeRAM()
		if freeRAM >= p.targetFreeRAM {
			break
		}
	}

	return freedMB, nil
}

// IdentifyMemoryHogs scans all processes and returns those using significant RAM
func IdentifyMemoryHogs() ([]MemoryHog, error) {
	processes, err := process.Processes()
	if err != nil {
		return nil, err
	}

	var hogs []MemoryHog
	for _, p := range processes {
		name, _ := p.Name()
		
		// Skip kernel threads and essential macOS services
		if isEssentialService(name) {
			continue
		}

		memInfo, err := p.MemoryInfo()
		if err != nil {
			continue
		}

		memMB := float64(memInfo.RSS) / 1024.0 / 1024.0
		
		// Only track processes > 20MB
		if memMB > 20.0 {
			cpu, _ := p.CPUPercent()
			hogs = append(hogs, MemoryHog{
				PID:     p.Pid,
				Name:    name,
				MemMB:   memMB,
				CPU:     cpu,
				KillEligible: true,
			})
		}
	}

	return hogs, nil
}

// isEssentialService prevents killing critical system processes
func isEssentialService(name string) bool {
	essential := []string{
		"kernel_task", "launchd", "WindowServer", "Finder",
		"system_prefs", "mds", "mdworker", "coreservicesuiagent",
		"swarm", "mlx_executor", "docker", "code", "node",
	}

	lowerName := strings.ToLower(name)
	for _, e := range essential {
		if strings.Contains(lowerName, e) {
			return true
		}
	}
	return false
}

// getFreeRAM returns available system memory in bytes
func getFreeRAM() (uint64, error) {
	// Use platform package in real impl, simplified here
	// On macOS: sysctl hw.memsize - vm_stat active * page_size
	// Placeholder: return 0 to trigger pruning if unsure
	// In production, call platform.GetAvailableMemory()
	return 0, fmt.Errorf("use platform.GetAvailableMemory()")
}

// GetHistory returns recent prune events for telemetry
func (p *Pruner) GetHistory() []PruneEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	
	// Return last 50 events
	if len(p.pruneHistory) > 50 {
		return p.pruneHistory[len(p.pruneHistory)-50:]
	}
	return p.pruneHistory
}

// CleanupOldLogs removes prune history older than 1 hour
func (p *Pruner) CleanupOldLogs() {
	p.mu.Lock()
	defer p.mu.Unlock()

	cutoff := time.Now().Add(-1 * time.Hour)
	filtered := make([]PruneEvent, 0)
	for _, e := range p.pruneHistory {
		if e.Timestamp.After(cutoff) {
			filtered = append(filtered, e)
		}
	}
	p.pruneHistory = filtered
}
