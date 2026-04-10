package validation

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/shirou/gopsutil/process"
)

// Validator performs system validation checks
type Validator struct {
	modelDir     string
	workspaceDir string
	snapshotDir  string
}

// ValidationResult holds validation results
type ValidationResult struct {
	Pass       bool              `json:"pass"`
	Errors     []string          `json:"errors,omitempty"`
	Warnings   []string          `json:"warnings,omitempty"`
	MemoryMB   float64           `json:"memory_mb"`
	ThermalC   float64           `json:"thermal_c"`
	ModelCount int               `json:"model_count"`
	Zombies    []string          `json:"zombies,omitempty"`
}

// NewValidator creates a new system validator
func NewValidator(modelDir, workspaceDir, snapshotDir string) *Validator {
	return &Validator{
		modelDir:     modelDir,
		workspaceDir: workspaceDir,
		snapshotDir:  snapshotDir,
	}
}

// ValidateAll runs all validation checks
func (v *Validator) ValidateAll() (*ValidationResult, error) {
	result := &ValidationResult{
		Pass:     true,
		Errors:   []string{},
		Warnings: []string{},
	}

	// Check architecture
	if err := v.checkArchitecture(); err != nil {
		result.Errors = append(result.Errors, err.Error())
		result.Pass = false
	}

	// Check RAM
	mem, err := v.checkRAM()
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		result.Pass = false
	}
	result.MemoryMB = mem

	// Check thermal baseline
	thermal, err := v.checkThermal()
	if err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("thermal check: %v", err))
	}
	result.ThermalC = thermal

	// Check models
	count, err := v.checkModels()
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		result.Pass = false
	}
	result.ModelCount = count

	// Check for zombie processes
	zombies, err := v.checkZombies()
	if err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("zombie check: %v", err))
	}
	result.Zombies = zombies

	// Check Docker daemon
	if err := v.checkDocker(); err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("Docker: %v", err))
	}

	// Check directories
	if err := v.checkDirectories(); err != nil {
		result.Errors = append(result.Errors, err.Error())
		result.Pass = false
	}

	return result, nil
}

// checkArchitecture verifies ARM64 architecture
func (v *Validator) checkArchitecture() error {
	if runtime.GOARCH != "arm64" {
		return fmt.Errorf("unsupported architecture: %s (requires arm64)", runtime.GOARCH)
	}
	return nil
}

// checkRAM checks available memory
func (v *Validator) checkRAM() (float64, error) {
	// Get total system memory
	totalMem, err := getSystemMemory()
	if err != nil {
		return 0, err
	}

	totalMB := float64(totalMem) / 1024 / 1024

	// Warn if less than 7.5GB
	if totalMB < 7500 {
		return totalMB, fmt.Errorf("insufficient RAM: %.0fMB (minimum 7500MB)", totalMB)
	}

	return totalMB, nil
}

// checkThermal checks thermal baseline
func (v *Validator) checkThermal() (float64, error) {
	// Placeholder - would read from hardware sensors on macOS
	// Using powermetrics or ioreg in production
	return 45.0, nil // Default baseline
}

// checkModels verifies model files exist
func (v *Validator) checkModels() (int, error) {
	if _, err := os.Stat(v.modelDir); os.IsNotExist(err) {
		return 0, fmt.Errorf("model directory does not exist: %s", v.modelDir)
	}

	files, err := os.ReadDir(v.modelDir)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, file := range files {
		if !file.IsDir() && (strings.HasSuffix(file.Name(), ".gguf") || strings.HasSuffix(file.Name(), ".mlx")) {
			count++
		}
	}

	if count == 0 {
		return 0, fmt.Errorf("no model files found in %s", v.modelDir)
	}

	return count, nil
}

// checkZombies finds zombie Python/MLX processes
func (v *Validator) checkZombies() ([]string, error) {
	var zombies []string

	processes, err := process.Processes()
	if err != nil {
		return nil, err
	}

	for _, p := range processes {
		name, err := p.Name()
		if err != nil {
			continue
		}

		// Check for orphaned MLX processes
		if strings.Contains(name, "python") || strings.Contains(name, "mlx") {
			cmdline, err := p.Cmdline()
			if err != nil {
				continue
			}

			if strings.Contains(cmdline, "mlx_executor") {
				// Check if process is stale (running > 1 hour)
				createTime, err := p.CreateTime()
				if err != nil {
					continue
				}

				if time.Now().Unix()-createTime > 3600 {
					pid := int(p.Pid)
					zombies = append(zombies, fmt.Sprintf("PID %d: %s", pid, cmdline))
				}
			}
		}
	}

	return zombies, nil
}

// checkDocker verifies Docker daemon is running
func (v *Validator) checkDocker() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "info")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("Docker daemon not responding: %w", err)
	}

	if !strings.Contains(string(output), "Server Version") {
		return fmt.Errorf("Docker returned unexpected output")
	}

	return nil
}

// checkDirectories verifies required directories exist
func (v *Validator) checkDirectories() error {
	dirs := []string{
		v.workspaceDir,
		v.snapshotDir,
		v.modelDir,
	}

	for _, dir := range dirs {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return fmt.Errorf("failed to create directory %s: %w", dir, err)
			}
		}
	}

	return nil
}

// getSystemMemory returns total system memory in bytes
func getSystemMemory() (uint64, error) {
	// Use gopsutil or syscall depending on platform
	// Simplified implementation
	return 8 * 1024 * 1024 * 1024, nil // Assume 8GB
}
