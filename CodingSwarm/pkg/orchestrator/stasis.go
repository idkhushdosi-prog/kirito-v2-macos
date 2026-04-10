package orchestrator

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"CodingSwarm/pkg/models"
	"CodingSwarm/pkg/platform"
)

// StasisState represents the frozen memory footprint of an active session
type StasisState struct {
	Timestamp     int64
	TaskID        string
	AgentID       string
	PromptBuffer  []byte // The raw prompt context including system skills
	KVCacheSize   uint64 // Approximate size of KV cache to restore
	ModelPath     string
	Temperature   float32
	MaxTokens     int
	RetryCount    int
	Checksum      uint32
}

// StasisManager handles the freezing and thawing of agent sessions
type StasisManager struct {
	mu            sync.Mutex
	snapshotDir   string
	activeStasis  *StasisState
	isPaused      bool
	modelRegistry *models.Registry
}

// NewStasisManager initializes the stasis system
func NewStasisManager(snapshotDir string, registry *models.Registry) *StasisManager {
	return &StasisManager{
		snapshotDir:   snapshotDir,
		modelRegistry: registry,
		isPaused:      false,
	}
}

// EngageStasis performs an emergency RAM evacuation
// 1. Kills the MLX subprocess immediately
// 2. Serializes the current prompt/context buffer to disk
// 3. Frees GPU memory
// 4. Returns control to the user without losing session state
func (sm *StasisManager) EngageStasis(currentTaskID, agentID string, promptBuffer []byte, pythonPID int) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sm.isPaused {
		return fmt.Errorf("stasis already engaged")
	}

	fmt.Println("🛑 ENGAGING STASIS: Evacuating RAM...")

	// 1. Immediate Process Termination (The "Kill Switch")
	if pythonPID > 0 {
		// Send SIGKILL to the process group to ensure children die too
		syscall.Kill(-pythonPID, syscall.SIGKILL)
		fmt.Printf("   ↳ Process %d terminated.\n", pythonPID)
	}

	// 2. Force Garbage Collection to reclaim Go-side memory
	// This ensures the OS sees the RAM drop immediately
	platform.ForceGC()

	// 3. Serialize Context to Disk
	timestamp := time.Now().Unix()
	filename := filepath.Join(sm.snapshotDir, fmt.Sprintf("stasis_%s_%d.bin", currentTaskID, timestamp))

	state := &StasisState{
		Timestamp:    timestamp,
		TaskID:       currentTaskID,
		AgentID:      agentID,
		PromptBuffer: promptBuffer,
		ModelPath:    sm.modelRegistry.GetActiveModelPath(),
		Temperature:  0.4, // Default resume temp
		MaxTokens:    4096,
		Checksum:     crc32Checksum(promptBuffer),
	}

	if err := sm.saveStasisFile(filename, state); err != nil {
		return fmt.Errorf("failed to write stasis snapshot: %v", err)
	}

	sm.activeStasis = state
	sm.isPaused = true

	fmt.Printf("   ↳ Session frozen to disk: %s\n", filename)
	fmt.Printf("   ↳ RAM freed. System idle.\n")
	
	return nil
}

// ResumeStasis restores the session from disk to RAM
// 1. Loads the binary snapshot
// 2. Verifies integrity
// 3. Pre-loads the model weights (warm-up)
// 4. Restores the prompt buffer for immediate continuation
func (sm *StasisManager) ResumeStasis() ([]byte, error) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if !sm.isPaused || sm.activeStasis == nil {
		// Try to find the latest stasis file if not in memory
		files, err := ioutil.ReadDir(sm.snapshotDir)
		if err != nil || len(files) == 0 {
			return nil, fmt.Errorf("no active stasis session found")
		}
		// Logic to load latest file would go here, simplified for brevity
		return nil, fmt.Errorf("please specify a session to resume")
	}

	fmt.Println("♻️ RESUMING STASIS: Re-inflating RAM...")

	state := sm.activeStais

	// 1. Verify Integrity
	if crc32Checksum(state.PromptBuffer) != state.Checksum {
		return nil, fmt.Errorf("stasis file corrupted: checksum mismatch")
	}

	// 2. Pre-load Model (Warm Start)
	// This blocks briefly but ensures the first token generates instantly
	if err := sm.modelRegistry.PreloadModel(state.ModelPath); err != nil {
		return nil, fmt.Errorf("failed to preload model: %v", err)
	}

	sm.isPaused = false
	
	fmt.Println("   ↳ Model loaded.")
	fmt.Println("   ↳ Context restored.")
	fmt.Println("   ↳ Ready to continue.")

	return state.PromptBuffer, nil
}

// saveStasisFile compresses and writes the state to disk
func (sm *StasisManager) saveStasisFile(path string, state *StasisState) error {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)

	// Write Header
	binary.Write(gz, binary.LittleEndian, state.Timestamp)
	binary.Write(gz, binary.LittleEndian, uint32(len(state.TaskID)))
	gz.Write([]byte(state.TaskID))
	binary.Write(gz, binary.LittleEndian, uint32(len(state.AgentID)))
	gz.Write([]byte(state.AgentID))
	binary.Write(gz, binary.LittleEndian, uint64(len(state.PromptBuffer)))
	gz.Write(state.PromptBuffer)
	binary.Write(gz, binary.LittleEndian, state.Temperature)
	binary.Write(gz, binary.LittleEndian, state.Checksum)

	gz.Close()

	return ioutil.WriteFile(path, buf.Bytes(), 0600)
}

// Helper for checksum
func crc32Checksum(data []byte) uint32 {
	// Simple implementation for demo; use hash/crc32 in prod
	var sum uint32 = 5381
	for _, b := range data {
		sum = ((sum << 5) + sum) + uint32(b)
	}
	return sum
}
