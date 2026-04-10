package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// SkillLoader handles loading and caching of skill files
type SkillLoader struct {
	skillsDir string
	cache     map[string]*SkillConfig
	mu        sync.RWMutex
}

// SkillConfig represents a complete skill configuration
type SkillConfig struct {
	ID           string   `json:"id"`
	Role         string   `json:"role"`
	Temperature  float64  `json:"temperature"`
	MaxTokens    int      `json:"max_tokens"`
	SystemPrompt string   `json:"system_prompt"`
	Workflow     []string `json:"workflow"`
	Rules        []string `json:"rules"`
	Avoid        []string `json:"avoid"`
	OutputFormat string   `json:"output_format"`
}

// NewSkillLoader creates a new skill loader
func NewSkillLoader(skillsDir string) (*SkillLoader, error) {
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("skills directory does not exist: %s", skillsDir)
	}

	loader := &SkillLoader{
		skillsDir: skillsDir,
		cache:     make(map[string]*SkillConfig),
	}

	// Pre-load all skills
	if err := loader.preloadAll(); err != nil {
		return nil, fmt.Errorf("failed to preload skills: %w", err)
	}

	return loader, nil
}

// preloadAll loads all skill files into cache
func (l *SkillLoader) preloadAll() error {
	files, err := os.ReadDir(l.skillsDir)
	if err != nil {
		return err
	}

	for _, file := range files {
		if filepath.Ext(file.Name()) != ".json" {
			continue
		}

		path := filepath.Join(l.skillsDir, file.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		var cfg SkillConfig
		if err := json.Unmarshal(data, &cfg); err != nil {
			continue
		}

		l.mu.Lock()
		l.cache[cfg.ID] = &cfg
		l.mu.Unlock()
	}

	return nil
}

// GetSkill retrieves a skill configuration by ID
func (l *SkillLoader) GetSkill(agentID string) (*SkillConfig, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if config, exists := l.cache[agentID]; exists {
		return config, nil
	}

	return nil, fmt.Errorf("skill not found: %s", agentID)
}

// GetAllSkills returns all loaded skill configurations
func (l *SkillLoader) GetAllSkills() []*SkillConfig {
	l.mu.RLock()
	defer l.mu.RUnlock()

	skills := make([]*SkillConfig, 0, len(l.cache))
	for _, cfg := range l.cache {
		skills = append(skills, cfg)
	}

	return skills
}

// BuildSystemPrompt constructs the system prompt with skill injection
func (l *SkillLoader) BuildSystemPrompt(agentID string) (string, error) {
	config, err := l.GetSkill(agentID)
	if err != nil {
		return "", err
	}

	prompt := fmt.Sprintf(`You are %s (%s).
Temperature: %.2f
Max Tokens: %d

%s

Follow this workflow:
`, config.Role, config.ID, config.Temperature, config.MaxTokens, config.SystemPrompt)

	for i, step := range config.Workflow {
		prompt += fmt.Sprintf("%d. %s\n", i+1, step)
	}

	prompt += "\nRules you must follow:\n"
	for _, rule := range config.Rules {
		prompt += fmt.Sprintf("- %s\n", rule)
	}

	prompt += "\nThings to avoid:\n"
	for _, avoid := range config.Avoid {
		prompt += fmt.Sprintf("- %s\n", avoid)
	}

	prompt += fmt.Sprintf("\nYour output must follow this format:\n%s", config.OutputFormat)

	return prompt, nil
}

// UpdateSkill updates a skill configuration and persists to disk
func (l *SkillLoader) UpdateSkill(agentID string, config *SkillConfig) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Update cache
	l.cache[agentID] = config

	// Persist to disk
	skillFile := filepath.Join(l.skillsDir, fmt.Sprintf("%s.skill.json", agentID))
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal skill config: %w", err)
	}

	// Write atomically
	tmpFile := skillFile + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	if err := os.Rename(tmpFile, skillFile); err != nil {
		return fmt.Errorf("failed to rename file: %w", err)
	}

	return nil
}

// GetAgentIDs returns all available agent IDs
func (l *SkillLoader) GetAgentIDs() []string {
	l.mu.RLock()
	defer l.mu.RUnlock()

	ids := make([]string, 0, len(l.cache))
	for id := range l.cache {
		ids = append(ids, id)
	}

	return ids
}
