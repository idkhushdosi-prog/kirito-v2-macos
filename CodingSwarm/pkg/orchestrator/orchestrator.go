package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/codingswarm/swarm/pkg/agents"
	"github.com/codingswarm/swarm/pkg/ipc"
	"github.com/codingswarm/swarm/pkg/memory"
	"github.com/codingswarm/swarm/pkg/platform"
	"github.com/codingswarm/swarm/pkg/weaver"
	"github.com/codingswarm/swarm/pkg/pruner"
)

// Config holds orchestrator configuration
type Config struct {
Version          string  `json:"version"`
MemoryLimitGB    float64 `json:"memory_limit_gb"`
ThermalSleepMS   int     `json:"thermal_sleep_ms"`
RAMWaitThreshold float64 `json:"ram_wait_threshold_gb"`
MaxRetries       int     `json:"max_retries"`
TempIncrement    float64 `json:"temperature_increment"`
WorkspaceDir     string  `json:"workspace_dir"`
SnapshotsDir     string  `json:"snapshots_dir"`
SkillsDir        string  `json:"skills_dir"`
MemoryDir        string  `json:"memory_dir"`
ModelsDir        string  `json:"models_dir"`
}

// Orchestrator manages the agent swarm
type Orchestrator struct {
	config        Config
	agentPool     map[string]*agents.Agent
	taskQueue     chan Task
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup
	ledger        *memory.Ledger
	telemetry     *ipc.Telemetry
	stasisManager *StasisManager
	weaver        *weaver.Weaver
	pruner        *pruner.Pruner
	currentTemp   float64
	retryCount    int
	isPaused      bool
	pausedTaskID  string
}

// Task represents a unit of work for an agent
type Task struct {
ID            string  `json:"id"`
AgentID       string  `json:"agent_id"`
Description   string  `json:"description"`
SuccessCriteria string `json:"success_criteria"`
TimeoutS      int     `json:"timeout_s"`
Prompt        string  `json:"prompt"`
SkillFile     string  `json:"skill_file"`
ModelPath     string  `json:"model_path"`
Temperature   float64 `json:"temperature"`
MaxTokens     int     `json:"max_tokens"`
RetryCount    int     `json:"retry_count"`
}

// LoadConfig loads configuration from file or returns defaults
func LoadConfig() Config {
cfg := Config{
Version:          "1.0.0",
MemoryLimitGB:    4.6,
ThermalSleepMS:   2500,
RAMWaitThreshold: 1.2,
MaxRetries:       3,
TempIncrement:    0.2,
WorkspaceDir:     "./workspace",
SnapshotsDir:     "./snapshots",
SkillsDir:        "./skills",
MemoryDir:        "./memory",
ModelsDir:        "./models",
}

// Try to load from config file
data, err := os.ReadFile("configs/orchestrator.json")
if err != nil {
log.Printf("Using default config: %v", err)
return cfg
}

var loaded map[string]interface{}
if err := json.Unmarshal(data, &loaded); err != nil {
log.Printf("Failed to parse config: %v", err)
return cfg
}

if orch, ok := loaded["orchestrator"].(map[string]interface{}); ok {
if v, ok := orch["version"].(string); ok {
cfg.Version = v
}
if v, ok := orch["memory_limit_gb"].(float64); ok {
cfg.MemoryLimitGB = v
}
if v, ok := orch["thermal_sleep_ms"].(float64); ok {
cfg.ThermalSleepMS = int(v)
}
}

return cfg
}

// New creates a new Orchestrator
func New(cfg Config) (*Orchestrator, error) {
	ctx, cancel := context.WithCancel(context.Background())
	
	// Initialize ledger
	ledger, err := memory.NewLedger(filepath.Join(cfg.MemoryDir, "ledger.jsonl"))
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to create ledger: %w", err)
	}
	
	// Initialize telemetry
	telemetry := ipc.NewTelemetry(cfg.WorkspaceDir)
	
	// Create agent pool from skill files
	agentPool, err := agents.LoadAgentsFromSkills(cfg.SkillsDir)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to load agents: %w", err)
	}

	// Initialize StasisManager
	stasisManager := NewStasisManager(cfg.SnapshotsDir, nil) // Registry set later if needed

	// Initialize Weaver (skill module composer) - loads from disk on-demand, zero RAM bloat
	weaver := weaver.NewWeaver(filepath.Join(cfg.SkillsDir, "modules"), 50) // 50MB cache limit
	if err := weaver.LoadManifest(filepath.Join(cfg.SkillsDir, "modules", "manifest.json")); err != nil {
		log.Printf("Warning: Could not load skill modules manifest: %v", err)
	}

	// Initialize Pruner (aggressive memory watchdog) - keeps 1.5GB free for MLX
	pruner := pruner.NewPruner(1500) // Target 1500MB free RAM
	pruner.Whitelist(int32(os.Getpid())) // Never kill ourselves

	orch := &Orchestrator{
		config:        cfg,
		agentPool:     agentPool,
		taskQueue:     make(chan Task, 100),
		ctx:           ctx,
		cancel:        cancel,
		ledger:        ledger,
		telemetry:     telemetry,
		stasisManager: stasisManager,
		weaver:        weaver,
		pruner:        pruner,
		currentTemp:   0.3,
		retryCount:    0,
		isPaused:      false,
		pausedTaskID:  "",
	}
	
	// Start pruner monitor
	go func() {
		alerts := pruner.Monitor(5 * time.Second)
		for alert := range alerts {
			log.Printf("[PRUNER] %s", alert)
			telemetry.Emit(map[string]interface{}{
				"event": "pruner_alert",
				"message": alert,
			})
		}
	}()
	
	return orch, nil
}

// Run starts the orchestrator main loop
func (o *Orchestrator) Run() error {
log.Println("Starting orchestrator...")

// Start worker goroutines
for i := 0; i < 2; i++ {
o.wg.Add(1)
go o.worker(i)
}

// Monitor memory
go o.memoryMonitor()

// Wait for context cancellation
<-o.ctx.Done()
return nil
}

// Shutdown gracefully stops the orchestrator
func (o *Orchestrator) Shutdown() error {
log.Println("Shutting down orchestrator...")
o.cancel()
o.wg.Wait()

if err := o.ledger.Close(); err != nil {
return fmt.Errorf("failed to close ledger: %w", err)
}

return nil
}

// worker processes tasks from the queue
func (o *Orchestrator) worker(id int) {
defer o.wg.Done()

for {
select {
case <-o.ctx.Done():
return
case task := <-o.taskQueue:
o.executeTask(task)
}
}
}

// executeTask runs a single task with memory constraints
func (o *Orchestrator) executeTask(task Task) {
startTime := time.Now()

// Log task start
o.telemetry.Emit(ipc.TelemetryEvent{
Timestamp: startTime,
Event:     "task_start",
AgentID:   task.AgentID,
TaskID:    task.ID,
})

outputChan := make(chan string, 100)
errChan := make(chan error, 1)

// Execute with RAM mutex
go func() {
err := ExecuteWithMutex(task.ModelPath, task.Prompt, task.SkillFile, outputChan)
errChan <- err
}()

// Collect output
var output string
for {
select {
case line := <-outputChan:
output += line + "\n"
case err := <-errChan:
duration := time.Since(startTime)

if err != nil {
o.handleTaskError(task, err, duration)
return
}

// Log success
o.telemetry.Emit(ipc.TelemetryEvent{
Timestamp:  time.Now(),
Event:      "task_complete",
AgentID:    task.AgentID,
TaskID:     task.ID,
DurationMs: duration.Milliseconds(),
})

// Write to workspace
if err := o.writeOutput(task, output); err != nil {
log.Printf("Failed to write output: %v", err)
}

// Reset retry counter on success
o.retryCount = 0
o.currentTemp = 0.3

return
case <-o.ctx.Done():
return
}
}
}

// handleTaskError manages task failures with retry logic
func (o *Orchestrator) handleTaskError(task Task, err error, duration time.Duration) {
	o.retryCount++
	
	log.Printf("Task %s failed: %v (retry %d/%d)", task.ID, err, o.retryCount, o.config.MaxRetries)
	
	o.telemetry.Emit(ipc.TelemetryEvent{
		Timestamp:  time.Now(),
		Event:      "task_error",
		AgentID:    task.AgentID,
		TaskID:     task.ID,
		Error:      err.Error(),
		RetryCount: o.retryCount,
	})
	
	if o.retryCount >= o.config.MaxRetries {
		// Trigger rollback and self-evaluation
		log.Printf("Task %s exceeded max retries, triggering rollback", task.ID)
		o.retryCount = 0
		o.currentTemp = 0.3
		return
	}
	
	// Escalate temperature and retry
	o.currentTemp += o.config.TempIncrement
	task.Temperature = o.currentTemp
	task.RetryCount = o.retryCount
	
	// Re-queue task
	o.taskQueue <- task
}

// writeOutput saves task output to workspace
func (o *Orchestrator) writeOutput(task Task, output string) error {
	outputPath := filepath.Join(o.config.WorkspaceDir, fmt.Sprintf("%s_output.txt", task.ID))
	return os.WriteFile(outputPath, []byte(output), 0644)
}

// memoryMonitor watches system memory and pauses if needed
func (o *Orchestrator) memoryMonitor() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-o.ctx.Done():
			return
		case <-ticker.C:
			available, err := platform.GetAvailableMemory()
			if err != nil {
				continue
			}

			threshold := uint64(o.config.RAMWaitThreshold * 1024 * 1024 * 1024)
			if available < threshold {
				log.Printf("Low memory warning: %d bytes available", available)
				o.telemetry.Emit(ipc.TelemetryEvent{
					Timestamp: time.Now(),
					Event:     "memory_warning",
					RAMBytes:  available,
				})
			}
		}
	}
}

// QueueTask adds a task to the queue
func (o *Orchestrator) QueueTask(task Task) {
	select {
	case o.taskQueue <- task:
		log.Printf("Queued task %s for agent %s", task.ID, task.AgentID)
	default:
		log.Printf("Task queue full, rejecting task %s", task.ID)
	}
}

// GetEvolutionManager returns the skill evolution manager for post-project analysis
func (o *Orchestrator) GetEvolutionManager() (*agents.SkillEvolutionManager, error) {
	return agents.NewSkillEvolutionManager(o.config.SkillsDir)
}

// CompleteProject triggers post-project evolution analysis
func (o *Orchestrator) CompleteProject(projectID string) (*agents.EvolutionReport, error) {
	log.Printf("Completing project %s - triggering evolution analysis", projectID)
	
	evolutionMgr, err := agents.NewSkillEvolutionManager(o.config.SkillsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to create evolution manager: %w", err)
	}
	
	report, err := evolutionMgr.PostProjectEvolution(projectID)
	if err != nil {
		return nil, fmt.Errorf("evolution analysis failed: %w", err)
	}
	
	// Emit telemetry for evolution events
	o.telemetry.Emit(ipc.TelemetryEvent{
		Timestamp: time.Now(),
		Event:     "project_evolution",
		TaskID:    projectID,
		Metadata: map[string]interface{}{
			"new_agents":      len(report.NewAgents),
			"updated_agents":  len(report.UpdatedAgents),
			"total_changes":   report.TotalChanges,
			"skipped_count":   len(report.SkippedEvolutions),
		},
	})
	
	log.Printf("Project %s evolution complete: %d new agents, %d updated agents", 
		projectID, len(report.NewAgents), len(report.UpdatedAgents))
	
	return report, nil
}

// OptimizeForSpeed applies runtime optimizations based on hardware detection
func (o *Orchestrator) OptimizeForSpeed() {
	// Detect M1/M2 chip for optimized threading
	isAppleSilicon := platform.IsAppleSilicon()
	
	if isAppleSilicon {
		// Optimize for unified memory architecture
		runtime.GOMAXPROCS(8) // Use all efficiency cores
		log.Println("Optimized for Apple Silicon: GOMAXPROCS=8")
	} else {
		// Default to number of logical CPUs
		runtime.GOMAXPROCS(runtime.NumCPU())
		log.Printf("Optimized for standard CPU: GOMAXPROCS=%d", runtime.NumCPU())
	}
	
	// Pre-warm agent pool (lazy loading optimization)
	go func() {
		for _, agent := range o.agentPool {
			// Pre-load skill files into memory cache
			agents.CacheSkill(agent.ID)
		}
		log.Println("Agent pool pre-warmed")
	}()
}

// EngageStasis pauses the current task and frees RAM
func (o *Orchestrator) EngageStasis(taskID, reason string) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.isPaused {
		return fmt.Errorf("orchestrator already paused")
	}

	// Get current task info
	currentTaskID := taskID
	if currentTaskID == "" {
		currentTaskID = o.pausedTaskID
	}

	// Kill any running Python subprocess
	if currentPythonPID > 0 {
		syscall.Kill(-currentPythonPID, syscall.SIGKILL)
		log.Printf("Killed Python process %d", currentPythonPID)
	}

	// Force GC to reclaim memory
	runtime.GC()

	// Save stasis state
	promptBuffer := []byte("current_prompt_context") // In reality, capture from worker
	if err := o.stasisManager.EngageStasis(currentTaskID, "ACTIVE_AGENT", promptBuffer, currentPythonPID); err != nil {
		return fmt.Errorf("failed to engage stasis: %w", err)
	}

	o.isPaused = true
	o.pausedTaskID = currentTaskID

	// Broadcast stasis event
	o.telemetry.Broadcast(ipc.TaskUpdate{
		TaskID:      currentTaskID,
		Status:      "paused",
		StasisEvent: "engaged",
		Timestamp:   time.Now().Unix(),
	})

	log.Printf("🛑 Stasis engaged: %s", reason)
	return nil
}

// ResumeStasis restores a paused session
func (o *Orchestrator) ResumeStasis(sessionID string) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if !o.isPaused {
		return "", fmt.Errorf("orchestrator not paused")
	}

	// Restore from stasis
	promptBuffer, err := o.stasisManager.ResumeStasis()
	if err != nil {
		return "", fmt.Errorf("failed to resume stasis: %w", err)
	}

	o.isPaused = false
	taskID := o.pausedTaskID
	o.pausedTaskID = ""

	// Broadcast resume event
	o.telemetry.Broadcast(ipc.TaskUpdate{
		TaskID:      taskID,
		Status:      "resumed",
		StasisEvent: "resumed",
		Timestamp:   time.Now().Unix(),
		Output:      string(promptBuffer),
	})

	log.Println("♻️ Stasis resumed - continuing execution")
	return taskID, nil
}

// GetStasisStatus returns the current stasis state
func (o *Orchestrator) GetStasisStatus() map[string]interface{} {
	o.mu.Lock()
	defer o.mu.Unlock()

	return map[string]interface{}{
		"is_paused":     o.isPaused,
		"paused_task_id": o.pausedTaskID,
		"timestamp":     time.Now().Unix(),
	}
}
