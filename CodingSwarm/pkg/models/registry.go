package models

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/codingswarm/swarm/pkg/platform"
)

// ModelInfo contains metadata about a loaded model
type ModelInfo struct {
	ID           string `json:"id"`
	Path         string `json:"path"`
	SHA256       string `json:"sha256"`
	Quantization string `json:"quantization"`
	RAMUsageMB   int    `json:"ram_usage_mb"`
	Loaded       bool   `json:"loaded"`
}

// Registry manages model loading and verification
type Registry struct {
	mu       sync.Mutex
	models   map[string]*ModelInfo
	modelDir string
}

// NewRegistry creates a new model registry
func NewRegistry(modelDir string) (*Registry, error) {
	if modelDir == "" {
		modelDir = "./models"
	}
	
	r := &Registry{
		models:   make(map[string]*ModelInfo),
		modelDir: modelDir,
	}
	
	if err := r.scanModels(); err != nil {
		return nil, fmt.Errorf("failed to scan models: %w", err)
	}
	
	return r, nil
}

// scanModels scans the model directory for available models
func (r *Registry) scanModels() error {
	entries, err := os.ReadDir(r.modelDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // No models yet
		}
		return err
	}
	
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		
		ext := filepath.Ext(entry.Name())
		if ext != ".gguf" && ext != ".mlx" {
			continue
		}
		
		modelPath := filepath.Join(r.modelDir, entry.Name())
		info, err := r.loadModelInfo(modelPath)
		if err != nil {
			continue // Skip invalid models
		}
		
		r.models[info.ID] = info
	}
	
	return nil
}

// loadModelInfo loads metadata for a model file
func (r *Registry) loadModelInfo(path string) (*ModelInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	
	// Calculate SHA256
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return nil, err
	}
	sha256sum := fmt.Sprintf("%x", hash.Sum(nil))
	
	// Get file size for RAM estimation
	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}
	
	// Estimate RAM usage (4-bit quantized models need ~1.2x their size in RAM)
	ramMB := int(stat.Size() * 1.2 / (1024 * 1024))
	
	// Determine quantization type from filename
	quant := "unknown"
	if strings.Contains(path, "q4_0") {
		quant = "Q4_0"
	} else if strings.Contains(path, "q4_k_m") {
		quant = "Q4_K_M"
	} else if strings.Contains(path, "mlx-4bit") {
		quant = "MLX-4bit"
	}
	
	return &ModelInfo{
		ID:           strings.TrimSuffix(filepath.Base(path), ext),
		Path:         path,
		SHA256:       sha256sum,
		Quantization: quant,
		RAMUsageMB:   ramMB,
		Loaded:       false,
	}, nil
}

// GetModel retrieves a model by ID
func (r *Registry) GetModel(id string) (*ModelInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	model, exists := r.models[id]
	if !exists {
		return nil, fmt.Errorf("model not found: %s", id)
	}
	
	return model, nil
}

// VerifyRAMBudget checks if loading a model would exceed RAM budget
func (r *Registry) VerifyRAMBudget(modelID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	model, exists := r.models[modelID]
	if !exists {
		return fmt.Errorf("model not found: %s", modelID)
	}
	
	availableRAM, err := platform.GetAvailableMemory()
	if err != nil {
		return fmt.Errorf("failed to check available memory: %w", err)
	}
	
	requiredRAM := uint64(model.RAMUsageMB) * 1024 * 1024
	if requiredRAM > availableRAM {
		return fmt.Errorf("insufficient RAM: need %d MB, have %d MB", 
			model.RAMUsageMB, availableRAM/(1024*1024))
	}
	
	return nil
}

// ListModels returns all available models
func (r *Registry) ListModels() []*ModelInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	models := make([]*ModelInfo, 0, len(r.models))
	for _, m := range r.models {
		models = append(models, m)
	}
	
	return models
}

// ValidateSHA256 verifies a model file's integrity
func (r *Registry) ValidateSHA256(modelID, expectedSHA256 string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	model, exists := r.models[modelID]
	if !exists {
		return fmt.Errorf("model not found: %s", modelID)
	}
	
	if model.SHA256 != expectedSHA256 {
		return fmt.Errorf("SHA256 mismatch: expected %s, got %s", 
			expectedSHA256, model.SHA256)
	}
	
	return nil
}
