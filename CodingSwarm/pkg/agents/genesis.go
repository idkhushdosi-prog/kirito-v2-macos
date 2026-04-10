package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// GenesisEngine handles dynamic agent creation
type GenesisEngine struct {
	skillsDir string
}

// NewGenesisEngine creates a new genesis engine
func NewGenesisEngine(skillsDir string) *GenesisEngine {
	return &GenesisEngine{
		skillsDir: skillsDir,
	}
}

// NewAgentSpec represents a request for a new agent
type NewAgentSpec struct {
	ID            string   `json:"id"`
	Role          string   `json:"role"`
	Temperature   float64  `json:"temperature"`
	MaxTokens     int      `json:"max_tokens"`
	SystemPrompt  string   `json:"system_prompt"`
	Workflow      []string `json:"workflow"`
	Rules         []string `json:"rules"`
	Avoid         []string `json:"avoid"`
	OutputFormat  string   `json:"output_format"`
	RequiresApproval bool  `json:"requires_approval"`
}

// DraftAgent creates a draft agent specification
func (g *GenesisEngine) DraftAgent(missingExpertise string, failedTaskContext string) (*NewAgentSpec, error) {
	// Generate agent based on missing expertise
	spec := &NewAgentSpec{
		ID:             fmt.Sprintf("GEN-%s", time.Now().Format("20060102-150405")),
		Role:           fmt.Sprintf("Auto-Generated %s Specialist", missingExpertise),
		Temperature:    0.4,
		MaxTokens:      4096,
		SystemPrompt:   fmt.Sprintf("You are a specialist in %s. You analyze failures and provide targeted fixes.", missingExpertise),
		Workflow: []string{
			"Analyze failure context",
			"Identify root cause",
			"Generate targeted solution",
			"Validate against constraints",
		},
		Rules: []string{
			"Focus on the specific failure mode",
			"Provide minimal, targeted fixes",
			"Preserve existing functionality",
		},
		Avoid: []string{
			"Over-engineering solutions",
			"Breaking existing APIs",
			"Ignoring error context",
		},
		OutputFormat:       "```json\n{\"fix\": \"...\", \"explanation\": \"...\"}\n```",
		RequiresApproval:   true,
	}

	return spec, nil
}

// SaveAgentDraft saves a draft agent specification
func (g *GenesisEngine) SaveAgentDraft(spec *NewAgentSpec) (string, error) {
	filename := filepath.Join(g.skillsDir, fmt.Sprintf("%s.skill.json.draft", spec.ID))
	
	data, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal agent spec: %w", err)
	}

	if err := os.WriteFile(filename, data, 0644); err != nil {
		return "", fmt.Errorf("failed to write draft file: %w", err)
	}

	return filename, nil
}

// PromoteAgent promotes a draft agent to a full skill file
func (g *GenesisEngine) PromoteAgent(agentID string) error {
	draftFile := filepath.Join(g.skillsDir, fmt.Sprintf("%s.skill.json.draft", agentID))
	finalFile := filepath.Join(g.skillsDir, fmt.Sprintf("%s.skill.json", agentID))

	// Read draft
	data, err := os.ReadFile(draftFile)
	if err != nil {
		return fmt.Errorf("failed to read draft: %w", err)
	}

	// Validate JSON
	var spec NewAgentSpec
	if err := json.Unmarshal(data, &spec); err != nil {
		return fmt.Errorf("invalid draft JSON: %w", err)
	}

	// Convert to skill config format
	skillConfig := map[string]interface{}{
		"id":            spec.ID,
		"role":          spec.Role,
		"temperature":   spec.Temperature,
		"max_tokens":    spec.MaxTokens,
		"system_prompt": spec.SystemPrompt,
		"workflow":      spec.Workflow,
		"rules":         spec.Rules,
		"avoid":         spec.Avoid,
		"output_format": spec.OutputFormat,
	}

	finalData, err := json.MarshalIndent(skillConfig, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal final config: %w", err)
	}

	// Write atomically
	tmpFile := finalFile + ".tmp"
	if err := os.WriteFile(tmpFile, finalData, 0644); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	if err := os.Rename(tmpFile, finalFile); err != nil {
		return fmt.Errorf("failed to rename file: %w", err)
	}

	// Remove draft
	os.Remove(draftFile)

	return nil
}

// ListDrafts returns all draft agent specifications
func (g *GenesisEngine) ListDrafts() ([]string, error) {
	files, err := os.ReadDir(g.skillsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read skills directory: %w", err)
	}

	var drafts []string
	for _, file := range files {
		if filepath.Ext(file.Name()) == ".draft" {
			drafts = append(drafts, file.Name())
		}
	}

	return drafts, nil
}

// DeleteDraft removes a draft agent specification
func (g *GenesisEngine) DeleteDraft(agentID string) error {
	draftFile := filepath.Join(g.skillsDir, fmt.Sprintf("%s.skill.json.draft", agentID))
	return os.Remove(draftFile)
}
