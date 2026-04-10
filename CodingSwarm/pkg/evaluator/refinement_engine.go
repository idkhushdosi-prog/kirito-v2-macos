package evaluator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RefinementEngine analyzes feedback and generates skill updates
type RefinementEngine struct {
	skillsDir string
}

// SkillUpdate represents an update to a skill file
type SkillUpdate struct {
	Issues          []Issue        `json:"issues"`
	Score           float64        `json:"score"`
	SkillUpdate     UpdatedSkill   `json:"skill_update"`
	LearnedMistakes []Mistake      `json:"learned_mistakes"`
}

// Issue represents a identified problem
type Issue struct {
	Type     string `json:"type"`
	Location string `json:"location"`
	FixPrompt string `json:"fix_prompt"`
}

// Mistake represents a learned mistake
type Mistake struct {
	ErrorPattern string `json:"error_pattern"`
	Correction   string `json:"correction"`
	Timestamp    string `json:"timestamp"`
}

// UpdatedSkill represents updated skill configuration
type UpdatedSkill struct {
	Temperature  *float64 `json:"temperature,omitempty"`
	MaxTokens    *int     `json:"max_tokens,omitempty"`
	SystemPrompt *string  `json:"system_prompt,omitempty"`
	Rules        []string `json:"rules,omitempty"`
	Avoid        []string `json:"avoid,omitempty"`
}

// NewRefinementEngine creates a new refinement engine
func NewRefinementEngine(skillsDir string) *RefinementEngine {
	return &RefinementEngine{
		skillsDir: skillsDir,
	}
}

// AnalyzeFeedback analyzes execution feedback and generates refinements
func (e *RefinementEngine) AnalyzeFeedback(feedback *ExecutionFeedback) (*SkillUpdate, error) {
	update := &SkillUpdate{
		Issues:          []Issue{},
		Score:           10.0,
		SkillUpdate:     UpdatedSkill{},
		LearnedMistakes: []Mistake{},
	}

	// Calculate score based on various metrics
	if feedback.ExitCode != 0 {
		update.Score -= 3.0
		update.Issues = append(update.Issues, Issue{
			Type:     "execution_failure",
			Location: "runtime",
			FixPrompt: fmt.Sprintf("The code failed to execute with exit code %d. Error: %s. Review error handling and edge cases.", feedback.ExitCode, feedback.Stderr),
		})
	}

	if feedback.TestPassRate < 0.8 {
		update.Score -= 2.0
		update.Issues = append(update.Issues, Issue{
			Type:     "low_test_coverage",
			Location: "tests",
			FixPrompt: fmt.Sprintf("Test pass rate is %.0f%%. Add more comprehensive tests covering edge cases and error conditions.", feedback.TestPassRate*100),
		})
	}

	if len(feedback.LintErrors) > 0 {
		update.Score -= float64(len(feedback.LintErrors)) * 0.5
		update.Issues = append(update.Issues, Issue{
			Type:     "lint_errors",
			Location: "source",
			FixPrompt: fmt.Sprintf("Found %d lint errors: %s. Fix code style and static analysis issues.", len(feedback.LintErrors), strings.Join(feedback.LintErrors, ", ")),
		})
	}

	if feedback.SecurityScore < 0.9 {
		update.Score -= 1.5
		update.Issues = append(update.Issues, Issue{
			Type:     "security_concerns",
			Location: "security",
			FixPrompt: fmt.Sprintf("Security score is %.1f. Review input validation, authentication, and data handling.", feedback.SecurityScore),
		})
	}

	// Generate learned mistakes from errors
	if feedback.Stderr != "" {
		errorPattern := e.extractErrorPattern(feedback.Stderr)
		if errorPattern != "" {
			update.LearnedMistakes = append(update.LearnedMistakes, Mistake{
				ErrorPattern: errorPattern,
				Correction:   fmt.Sprintf("Avoid patterns that cause: %s", errorPattern),
				Timestamp:    feedback.Timestamp.Format("2006-01-02T15:04:05Z"),
			})
		}
	}

	// Suggest temperature adjustment for retries
	if feedback.ExitCode != 0 {
		newTemp := 0.2 // Default increase
		update.SkillUpdate.Temperature = &newTemp
	}

	// Suggest rules/avoid additions based on errors
	if len(feedback.LintErrors) > 0 {
		update.SkillUpdate.Avoid = append(update.SkillUpdate.Avoid, "Ignoring linter warnings")
	}

	if feedback.SecurityScore < 0.9 {
		update.SkillUpdate.Rules = append(update.SkillUpdate.Rules, "Validate all inputs strictly", "Use parameterized queries", "Never log sensitive data")
	}

	// Ensure score is within bounds
	if update.Score < 0 {
		update.Score = 0
	}
	if update.Score > 10 {
		update.Score = 10
	}

	return update, nil
}

// ApplyUpdate applies a skill update to disk
func (e *RefinementEngine) ApplyUpdate(agentID string, update *SkillUpdate) error {
	skillFile := filepath.Join(e.skillsDir, fmt.Sprintf("%s.skill.json", agentID))

	// Read existing skill config
	data, err := os.ReadFile(skillFile)
	if err != nil {
		return fmt.Errorf("failed to read skill file: %w", err)
	}

	var skillConfig map[string]interface{}
	if err := json.Unmarshal(data, &skillConfig); err != nil {
		return fmt.Errorf("failed to parse skill file: %w", err)
	}

	// Apply updates
	if update.SkillUpdate.Temperature != nil {
		currentTemp, ok := skillConfig["temperature"].(float64)
		if ok {
			skillConfig["temperature"] = currentTemp + *update.SkillUpdate.Temperature
		}
	}

	if update.SkillUpdate.MaxTokens != nil {
		skillConfig["max_tokens"] = *update.SkillUpdate.MaxTokens
	}

	if update.SkillUpdate.SystemPrompt != nil {
		currentPrompt, ok := skillConfig["system_prompt"].(string)
		if ok {
			skillConfig["system_prompt"] = currentPrompt + "\n\nADDITIONAL INSTRUCTIONS:\n" + *update.SkillUpdate.SystemPrompt
		}
	}

	if len(update.SkillUpdate.Rules) > 0 {
		currentRules, ok := skillConfig["rules"].([]interface{})
		if !ok {
			currentRules = []interface{}{}
		}
		for _, rule := range update.SkillUpdate.Rules {
			currentRules = append(currentRules, rule)
		}
		skillConfig["rules"] = currentRules
	}

	if len(update.SkillUpdate.Avoid) > 0 {
		currentAvoid, ok := skillConfig["avoid"].([]interface{})
		if !ok {
			currentAvoid = []interface{}{}
		}
		for _, avoid := range update.SkillUpdate.Avoid {
			currentAvoid = append(currentAvoid, avoid)
		}
		skillConfig["avoid"] = currentAvoid
	}

	// Add learned mistakes if field exists
	if _, exists := skillConfig["learned_mistakes"]; !exists {
		skillConfig["learned_mistakes"] = []interface{}{}
	}

	mistakes, _ := skillConfig["learned_mistakes"].([]interface{})
	for _, mistake := range update.LearnedMistakes {
		mistakeMap := map[string]interface{}{
			"error_pattern": mistake.ErrorPattern,
			"correction":    mistake.Correction,
			"timestamp":     mistake.Timestamp,
		}
		mistakes = append(mistakes, mistakeMap)
	}
	skillConfig["learned_mistakes"] = mistakes

	// Write atomically
	finalData, err := json.MarshalIndent(skillConfig, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal updated config: %w", err)
	}

	tmpFile := skillFile + ".tmp"
	if err := os.WriteFile(tmpFile, finalData, 0644); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	if err := os.Rename(tmpFile, skillFile); err != nil {
		return fmt.Errorf("failed to rename file: %w", err)
	}

	return nil
}

// extractErrorPattern extracts a concise error pattern from stderr
func (e *RefinementEngine) extractErrorPattern(stderr string) string {
	lines := strings.Split(stderr, "\n")
	if len(lines) == 0 {
		return ""
	}

	// Take first non-empty line as error pattern
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "Traceback") {
			if len(trimmed) > 200 {
				return trimmed[:200] + "..."
			}
			return trimmed
		}
	}

	return ""
}

// GenerateFixPrompt generates a targeted fix prompt from feedback
func (e *RefinementEngine) GenerateFixPrompt(feedback *ExecutionFeedback) string {
	var prompt strings.Builder

	prompt.WriteString("Based on the following execution feedback, generate a targeted fix:\n\n")

	if feedback.ExitCode != 0 {
		prompt.WriteString(fmt.Sprintf("ERROR: Exit code %d\n", feedback.ExitCode))
		prompt.WriteString(fmt.Sprintf("STDERR: %s\n\n", feedback.Stderr))
	}

	if len(feedback.LintErrors) > 0 {
		prompt.WriteString(fmt.Sprintf("LINT ERRORS: %s\n\n", strings.Join(feedback.LintErrors, ", ")))
	}

	if feedback.TestPassRate < 1.0 {
		prompt.WriteString(fmt.Sprintf("TEST FAILURES: %.0f%% pass rate\n\n", feedback.TestPassRate*100))
	}

	prompt.WriteString("Requirements:\n")
	prompt.WriteString("1. Preserve existing functionality\n")
	prompt.WriteString("2. Make minimal changes to fix the issue\n")
	prompt.WriteString("3. Add appropriate error handling\n")
	prompt.WriteString("4. Ensure all tests pass\n")

	return prompt.String()
}
