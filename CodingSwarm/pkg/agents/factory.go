package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Agent represents a runtime agent instance
type Agent struct {
	ID           string
	Role         string
	Config       *AgentConfig
	SkillFile    string
	ModelPath    string
	Temperature  float64
	MaxTokens    int
	RetryCount   int
	LastExecTime time.Time
}

// AgentConfig holds the complete agent configuration
type AgentConfig struct {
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

// NewAgentFactory creates a new agent factory
func NewAgentFactory(skillsDir string) (*AgentFactory, error) {
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("skills directory does not exist: %s", skillsDir)
	}
	return &AgentFactory{
		skillsDir: skillsDir,
		cache:     make(map[string]*AgentConfig),
	}, nil
}

// LoadAgent loads an agent configuration from a skill file
func (f *AgentFactory) LoadAgent(agentID string) (*AgentConfig, error) {
	// Check cache first
	if config, exists := f.cache[agentID]; exists {
		return config, nil
	}

	// Find skill file
	skillFile := filepath.Join(f.skillsDir, fmt.Sprintf("%s.skill.json", agentID))
	if _, err := os.Stat(skillFile); os.IsNotExist(err) {
		// Try to find by role name
		files, err := os.ReadDir(f.skillsDir)
		if err != nil {
			return nil, fmt.Errorf("failed to read skills directory: %w", err)
		}

		for _, file := range files {
			if filepath.Ext(file.Name()) == ".json" {
				path := filepath.Join(f.skillsDir, file.Name())
				data, err := os.ReadFile(path)
				if err != nil {
					continue
				}

				var cfg AgentConfig
				if err := json.Unmarshal(data, &cfg); err != nil {
					continue
				}

				if cfg.ID == agentID {
					f.cache[agentID] = &cfg
					return &cfg, nil
				}
			}
		}
		return nil, fmt.Errorf("agent not found: %s", agentID)
	}

	// Read skill file
	data, err := os.ReadFile(skillFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read skill file: %w", err)
	}

	var config AgentConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse skill file: %w", err)
	}

	f.cache[agentID] = &config
	return &config, nil
}

// ListAgents returns all available agent IDs
func (f *AgentFactory) ListAgents() ([]string, error) {
	files, err := os.ReadDir(f.skillsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read skills directory: %w", err)
	}

	var agents []string
	for _, file := range files {
		if filepath.Ext(file.Name()) == ".json" {
			agentID := file.Name()[:len(file.Name())-len(".skill.json")]
			agents = append(agents, agentID)
		}
	}

	return agents, nil
}

// BuildPrompt constructs the full prompt with skill injection
func (f *AgentFactory) BuildPrompt(agentID string, userPrompt string) (string, error) {
	config, err := f.LoadAgent(agentID)
	if err != nil {
		return "", err
	}

	// Build skill prefix
	skillPrefix := fmt.Sprintf(`ROLE: %s
ID: %s
TEMPERATURE: %.2f
MAX_TOKENS: %d

SYSTEM PROMPT:
%s

WORKFLOW:
`, config.Role, config.ID, config.Temperature, config.MaxTokens, config.SystemPrompt)

	for i, step := range config.Workflow {
		skillPrefix += fmt.Sprintf("%d. %s\n", i+1, step)
	}

	skillPrefix += "\nRULES:\n"
	for _, rule := range config.Rules {
		skillPrefix += fmt.Sprintf("- %s\n", rule)
	}

	skillPrefix += "\nAVOID:\n"
	for _, avoid := range config.Avoid {
		skillPrefix += fmt.Sprintf("- %s\n", avoid)
	}

	skillPrefix += fmt.Sprintf("\nOUTPUT FORMAT:\n%s\n\nUSER REQUEST:\n%s", config.OutputFormat, userPrompt)

	return skillPrefix, nil
}

// LoadAgentsFromSkills loads all agents from skill files
func LoadAgentsFromSkills(skillsDir string) (map[string]*Agent, error) {
factory, err := NewAgentFactory(skillsDir)
if err != nil {
return nil, err
}

files, err := os.ReadDir(skillsDir)
if err != nil {
return nil, fmt.Errorf("failed to read skills directory: %w", err)
}

agents := make(map[string]*Agent)
for _, file := range files {
if filepath.Ext(file.Name()) != ".json" {
continue
}

agentID := file.Name()[:len(file.Name())-len(".skill.json")]
config, err := factory.LoadAgent(agentID)
if err != nil {
continue
}

agents[agentID] = &Agent{
ID:          config.ID,
Role:        config.Role,
Config:      config,
SkillFile:   filepath.Join(skillsDir, file.Name()),
Temperature: config.Temperature,
MaxTokens:   config.MaxTokens,
}
}

return agents, nil
}
