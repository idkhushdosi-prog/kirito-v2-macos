package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// SkillEvolutionManager handles post-project skill evolution
type SkillEvolutionManager struct {
	skillsDir       string
	gapAnalyzer     *GapAnalyzer
	mu              sync.Mutex
	evolutionHistory []EvolutionRecord
}

// EvolutionRecord tracks a skill evolution event
type EvolutionRecord struct {
	Timestamp    time.Time        `json:"timestamp"`
	ProjectID    string           `json:"project_id"`
	AgentID      string           `json:"agent_id"`
	EvolutionType EvolutionType   `json:"evolution_type"`
	Changes      []string         `json:"changes"`
	BeforeState  SkillConfig      `json:"before_state"`
	AfterState   SkillConfig      `json:"after_state"`
	TriggerReason string          `json:"trigger_reason"`
}

// EvolutionType defines the type of evolution
type EvolutionType string

const (
	EvolutionTypeNewAgent    EvolutionType = "NEW_AGENT"
	EvolutionTypeSkillUpdate EvolutionType = "SKILL_UPDATE"
	EvolutionTypeTempAdjust  EvolutionType = "TEMPERATURE_ADJUST"
	EvolutionTypeRuleAdd     EvolutionType = "RULE_ADDITION"
	EvolutionTypePromptRefine EvolutionType = "PROMPT_REFINEMENT"
)

// NewSkillEvolutionManager creates a new evolution manager
func NewSkillEvolutionManager(skillsDir string) (*SkillEvolutionManager, error) {
	gapAnalyzer, err := NewGapAnalyzer(skillsDir, 10) // Analyze last 10 projects
	if err != nil {
		return nil, fmt.Errorf("failed to create gap analyzer: %w", err)
	}

	return &SkillEvolutionManager{
		skillsDir:       skillsDir,
		gapAnalyzer:     gapAnalyzer,
		evolutionHistory: []EvolutionRecord{},
	}, nil
}

// PostProjectEvolution runs after project completion to evolve skills
func (sem *SkillEvolutionManager) PostProjectEvolution(projectID string) (*EvolutionReport, error) {
	sem.mu.Lock()
	defer sem.mu.Unlock()

	report := &EvolutionReport{
		ProjectID:    projectID,
		Timestamp:    time.Now(),
		NewAgents:    []SuggestedAgent{},
		UpdatedAgents: []EvolutionRecord{},
		SkippedEvolutions: []string{},
	}

	// Step 1: Analyze gaps from completed project
	gapAnalysis, err := sem.gapAnalyzer.AnalyzeProjectGaps(projectID)
	if err != nil {
		return nil, fmt.Errorf("gap analysis failed: %w", err)
	}

	// Step 2: Create new agents for identified gaps
	for _, suggested := range gapAnalysis.SuggestedAgents {
		if suggested.Confidence < 0.6 {
			report.SkippedEvolutions = append(report.SkippedEvolutions, 
				fmt.Sprintf("Low confidence (%.2f) for %s", suggested.Confidence, suggested.ProposedID))
			continue
		}

		// Create new agent skill file
		err := sem.createNewAgent(suggested, projectID)
		if err != nil {
			report.SkippedEvolutions = append(report.SkippedEvolutions,
				fmt.Sprintf("Failed to create %s: %v", suggested.ProposedID, err))
			continue
		}

		report.NewAgents = append(report.NewAgents, suggested)
		
		// Record evolution
		sem.evolutionHistory = append(sem.evolutionHistory, EvolutionRecord{
			Timestamp:    time.Now(),
			ProjectID:    projectID,
			AgentID:      suggested.ProposedID,
			EvolutionType: EvolutionTypeNewAgent,
			Changes:      []string{"Created new agent based on capability gap"},
			TriggerReason: fmt.Sprintf("Gap analysis: impact score %.2f", suggested.Confidence),
		})
	}

	// Step 3: Evolve underperforming agents
	for _, underperforming := range gapAnalysis.Underperforming {
		err := sem.evolveUnderperformingAgent(underperforming, projectID, report)
		if err != nil {
			report.SkippedEvolutions = append(report.SkippedEvolutions,
				fmt.Sprintf("Failed to evolve %s: %v", underperforming.AgentID, err))
		}
	}

	// Step 4: Persist evolution history
	err = sem.persistEvolutionHistory()
	if err != nil {
		return nil, fmt.Errorf("failed to persist evolution history: %w", err)
	}

	return report, nil
}

// createNewAgent creates a new agent skill file
func (sem *SkillEvolutionManager) createNewAgent(suggested SuggestedAgent, projectID string) error {
	skillConfig := SkillConfig{
		ID:           suggested.ProposedID,
		Role:         suggested.ProposedRole,
		Temperature:  suggested.Temperature,
		MaxTokens:    suggested.MaxTokens,
		SystemPrompt: suggested.SystemPrompt,
		Workflow:     suggested.Workflow,
		Rules:        suggested.Rules,
		Avoid:        suggested.Avoid,
		OutputFormat: suggested.OutputFormat,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
		Version:      "1.0.0",
		LearnedMistakes: []LearnedMistake{},
		ParentAgents:   []string{}, // Could track which agents suggested this
	}

	filePath := filepath.Join(sem.skillsDir, fmt.Sprintf("%s.skill.json", 
		filepath.Base(suggested.ProposedID)))

	data, err := json.MarshalIndent(skillConfig, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal skill config: %w", err)
	}

	// Write atomically
	tmpFile := filePath + ".tmp"
	err = os.WriteFile(tmpFile, data, 0644)
	if err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	err = os.Rename(tmpFile, filePath)
	if err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("failed to rename file: %w", err)
	}

	return nil
}

// evolveUnderperformingAgent updates an existing agent's skills
func (sem *SkillEvolutionManager) evolveUnderperformingAgent(
	underperforming UnderperformingAgent, 
	projectID string, 
	report *EvolutionReport) error {

	// Load current skill config
	filePath := filepath.Join(sem.skillsDir, fmt.Sprintf("%s.skill.json", 
		filepath.Base(underperforming.AgentID)))
	
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read skill file: %w", err)
	}

	var current SkillConfig
	err = json.Unmarshal(data, &current)
	if err != nil {
		return fmt.Errorf("failed to unmarshal skill config: %w", err)
	}

	beforeState := current
	changes := []string{}

	// Evolution strategy 1: Adjust temperature based on failure type
	if underperforming.FailureRate > 0.5 {
		// Increase temperature for more creative solutions
		current.Temperature = min(current.Temperature+0.1, 0.8)
		changes = append(changes, fmt.Sprintf("Temperature increased to %.2f", current.Temperature))
		
		record := EvolutionRecord{
			Timestamp:    time.Now(),
			ProjectID:    projectID,
			AgentID:      current.ID,
			EvolutionType: EvolutionTypeTempAdjust,
			Changes:      []string{changes[len(changes)-1]},
			BeforeState:  beforeState,
			AfterState:   current,
			TriggerReason: fmt.Sprintf("High failure rate: %.2f", underperforming.FailureRate),
		}
		sem.evolutionHistory = append(sem.evolutionHistory, record)
	}

	// Evolution strategy 2: Add rules based on common errors
	newRules := sem.generateEvolutionRules(underperforming.CommonErrors, current.Rules)
	if len(newRules) > 0 {
		current.Rules = append(current.Rules, newRules...)
		changes = append(changes, fmt.Sprintf("Added %d new rules", len(newRules)))
		
		record := EvolutionRecord{
			Timestamp:    time.Now(),
			ProjectID:    projectID,
			AgentID:      current.ID,
			EvolutionType: EvolutionTypeRuleAdd,
			Changes:      newRules,
			BeforeState:  beforeState,
			AfterState:   current,
			TriggerReason: "Common error patterns detected",
		}
		sem.evolutionHistory = append(sem.evolutionHistory, record)
	}

	// Evolution strategy 3: Refine system prompt with learned lessons
	if underperforming.AvgRetryCount > 2.0 {
		refinedPrompt := sem.refineSystemPrompt(current.SystemPrompt, underperforming.EvolutionNeeded)
		if refinedPrompt != current.SystemPrompt {
			beforePrompt := current.SystemPrompt
			current.SystemPrompt = refinedPrompt
			changes = append(changes, "System prompt refined with evolution insights")
			
			record := EvolutionRecord{
				Timestamp:    time.Now(),
				ProjectID:    projectID,
				AgentID:      current.ID,
				EvolutionType: EvolutionTypePromptRefine,
				Changes:      []string{"System prompt updated"},
				BeforeState:  beforeState,
				AfterState:   current,
				TriggerReason: fmt.Sprintf("High retry count: %.2f", underperforming.AvgRetryCount),
			}
			sem.evolutionHistory = append(sem.evolutionHistory, record)
			
			// Store the before prompt in case we need to rollback
			_ = beforePrompt // Could store in version history
		}
	}

	// Add learned mistake
	if len(underperforming.CommonErrors) > 0 {
		mistake := LearnedMistake{
			Timestamp:   time.Now(),
			ErrorPattern: underperforming.CommonErrors[0],
			FixStrategy: underperforming.EvolutionNeeded,
			OccurrenceCount: 1,
		}
		current.LearnedMistakes = append(current.LearnedMistakes, mistake)
		changes = append(changes, "Added learned mistake pattern")
	}

	// Only save if changes were made
	if len(changes) == 0 {
		report.SkippedEvolutions = append(report.SkippedEvolutions,
			fmt.Sprintf("No beneficial evolution identified for %s", current.ID))
		return nil
	}

	// Save updated skill config
	current.UpdatedAt = time.Now()
	current.Version = incrementVersion(current.Version)

	data, err = json.MarshalIndent(current, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal updated skill config: %w", err)
	}

	// Write atomically
	tmpFile := filePath + ".tmp"
	err = os.WriteFile(tmpFile, data, 0644)
	if err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	err = os.Rename(tmpFile, filePath)
	if err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("failed to rename file: %w", err)
	}

	// Add to report
	report.UpdatedAgents = append(report.UpdatedAgents, EvolutionRecord{
		Timestamp:    time.Now(),
		ProjectID:    projectID,
		AgentID:      current.ID,
		EvolutionType: EvolutionTypeSkillUpdate,
		Changes:      changes,
		BeforeState:  beforeState,
		AfterState:   current,
		TriggerReason: underperforming.EvolutionNeeded,
	})

	return nil
}

// generateEvolutionRules generates new rules based on error patterns
func (sem *SkillEvolutionManager) generateEvolutionRules(errors, existingRules []string) []string {
	var newRules []string
	
	errorLower := ""
	if len(errors) > 0 {
		errorLower = strings.ToLower(errors[0])
	}

	ruleSuggestions := map[string]string{
		"syntax":       "Always validate syntax before outputting code",
		"memory":       "Implement explicit memory management and cleanup",
		"null":         "Check for null/nil values before dereferencing",
		"type":         "Enforce strict type checking and conversion",
		"boundary":     "Validate array/string boundaries before access",
		"concurrency":  "Use proper synchronization for concurrent operations",
		"resource":     "Ensure all resources are properly closed after use",
		"validation":   "Validate all inputs before processing",
		"error":        "Handle all error cases explicitly",
	}

	for pattern, rule := range ruleSuggestions {
		if strings.Contains(errorLower, pattern) {
			// Check if rule already exists
			exists := false
			for _, existing := range existingRules {
				if strings.Contains(strings.ToLower(existing), pattern) {
					exists = true
					break
				}
			}
			
			if !exists {
				newRules = append(newRules, rule)
			}
		}
	}

	return newRules
}

// refineSystemPrompt enhances the system prompt with evolution insights
func (sem *SkillEvolutionManager) refineSystemPrompt(currentPrompt, evolutionNeeded string) string {
	// Add specific guidance based on evolution needs
	additions := map[string]string{
		"Improve syntax validation": "\n\nCRITICAL: Always validate syntax before outputting code. Use language-specific parsers when possible.",
		"Optimize memory usage": "\n\nCRITICAL: Prioritize memory efficiency. Pre-allocate slices, avoid unnecessary copies, and clear caches.",
		"algorithmic efficiency": "\n\nCRITICAL: Focus on algorithmic complexity. Prefer O(n log n) or better algorithms. Avoid nested loops when possible.",
		"security awareness": "\n\nCRITICAL: Enforce security best practices. Validate all inputs, use parameterized queries, and follow OWASP guidelines.",
		"test coverage": "\n\nCRITICAL: Write comprehensive tests. Cover edge cases, error conditions, and boundary values.",
	}

	for trigger, addition := range additions {
		if strings.Contains(evolutionNeeded, trigger) {
			return currentPrompt + addition
		}
	}

	// Generic enhancement if no specific match
	return currentPrompt + "\n\nNOTE: Learn from past failures and continuously improve output quality."
}

// persistEvolutionHistory saves evolution history to disk
func (sem *SkillEvolutionManager) persistEvolutionHistory() error {
	historyFile := filepath.Join(filepath.Dir(sem.skillsDir), "memory", "evolution_history.jsonl")
	
	// Ensure directory exists
	dir := filepath.Dir(historyFile)
	err := os.MkdirAll(dir, 0755)
	if err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Append to JSONL file
	f, err := os.OpenFile(historyFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("failed to open history file: %w", err)
	}
	defer f.Close()

	for _, record := range sem.evolutionHistory {
		data, err := json.Marshal(record)
		if err != nil {
			continue // Skip malformed records
		}
		
		_, err = f.WriteString(string(data) + "\n")
		if err != nil {
			return fmt.Errorf("failed to write record: %w", err)
		}
	}

	return nil
}

// EvolutionReport summarizes post-project evolution results
type EvolutionReport struct {
	ProjectID         string            `json:"project_id"`
	Timestamp         time.Time         `json:"timestamp"`
	NewAgents         []SuggestedAgent  `json:"new_agents"`
	UpdatedAgents     []EvolutionRecord `json:"updated_agents"`
	SkippedEvolutions []string          `json:"skipped_evolutions"`
	TotalChanges      int               `json:"total_changes"`
}

// Helper functions
func incrementVersion(version string) string {
	// Simple version increment: 1.0.0 -> 1.0.1
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return "1.0.1"
	}
	
	// Increment patch version
	parts[2] = fmt.Sprintf("%d", parseInt(parts[2])+1)
	return strings.Join(parts, ".")
}

func parseInt(s string) int {
	var i int
	fmt.Sscanf(s, "%d", &i)
	return i
}
