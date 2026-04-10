package unit

import (
	"os"
	"strings"
	"testing"

	"github.com/codingswarm/swarm/pkg/agents"
)

// TestSkillInjection verifies skill JSON files are loaded and formatted correctly
func TestSkillInjection(t *testing.T) {
	skillDir := "../../skills"
	
	// List all skill files
	files, err := os.ReadDir(skillDir)
	if err != nil {
		t.Fatalf("Failed to read skills directory: %v", err)
	}

	requiredFields := []string{"id", "role", "temperature", "max_tokens", "system_prompt", "workflow", "rules", "avoid", "output_format"}

	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".skill.json") {
			continue
		}

		t.Run(file.Name(), func(t *testing.T) {
			path := skillDir + "/" + file.Name()
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("Failed to read %s: %v", file.Name(), err)
			}

			content := string(data)

			// Verify all required fields exist
			for _, field := range requiredFields {
				if !strings.Contains(content, `"`+field+`"`) {
					t.Errorf("Missing required field '%s' in %s", field, file.Name())
				}
			}

			// Verify temperature is valid (0.0 - 1.0)
			if strings.Contains(content, `"temperature"`) {
				// Basic validation - should contain a decimal
				if !strings.Contains(content, `"temperature": 0.`) && 
				   !strings.Contains(content, `"temperature": 1.0`) {
					t.Error("Temperature should be between 0.0 and 1.0")
				}
			}

			// Verify no placeholders
			placeholderPatterns := []string{
				"// TODO",
				"// ...",
				"/* TODO */",
				"FIXME",
				"XXX",
				"<replace",
				"${",
			}
			for _, pattern := range placeholderPatterns {
				if strings.Contains(content, pattern) {
					t.Errorf("Found placeholder pattern '%s' in %s", pattern, file.Name())
				}
			}
		})
	}
}

// TestSkillLoader verifies the skill loader parses JSON correctly
func TestSkillLoader(t *testing.T) {
	tests := []struct {
		name        string
		jsonContent string
		expectError bool
	}{
		{
			name: "valid skill file",
			jsonContent: `{
				"id": "TEST-AGT",
				"role": "Test Agent",
				"temperature": 0.5,
				"max_tokens": 2048,
				"system_prompt": "You are a test agent.",
				"workflow": ["step1", "step2"],
				"rules": ["rule1"],
				"avoid": ["bad thing"],
				"output_format": "{\"result\": \"...\"}"
			}`,
			expectError: false,
		},
		{
			name: "missing id field",
			jsonContent: `{
				"role": "Test Agent",
				"temperature": 0.5
			}`,
			expectError: true,
		},
		{
			name: "invalid temperature",
			jsonContent: `{
				"id": "TEST",
				"temperature": 1.5
			}`,
			expectError: true,
		},
		{
			name:        "invalid JSON",
			jsonContent: `{invalid json}`,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			skill, err := agents.ParseSkillJSON([]byte(tt.jsonContent))
			
			if tt.expectError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}

			if !tt.expectError && skill != nil {
				if skill.ID == "" {
					t.Error("Parsed skill ID should not be empty")
				}
				if skill.Temperature < 0 || skill.Temperature > 1 {
					t.Error("Parsed temperature should be between 0 and 1")
				}
			}
		})
	}
}

// TestSkillPromptGeneration verifies prompt prefix generation
func TestSkillPromptGeneration(t *testing.T) {
	skill := &agents.Skill{
		ID:           "TEST-AGT",
		Role:         "Test Agent",
		Temperature:  0.5,
		MaxTokens:    2048,
		SystemPrompt: "You are a test agent.",
		Workflow:     []string{"step1", "step2"},
		Rules:        []string{"rule1", "rule2"},
		Avoid:        []string{"bad thing", "worse thing"},
		OutputFormat: "{\"result\": \"value\"}",
	}

	prompt := agents.GenerateSkillPrefix(skill)

	requiredSections := []string{
		"ROLE:",
		"RULES:",
		"AVOID:",
		"You are a test agent.",
		"rule1",
		"rule2",
		"bad thing",
	}

	for _, section := range requiredSections {
		if !strings.Contains(prompt, section) {
			t.Errorf("Generated prompt missing required section: %s", section)
		}
	}
}
