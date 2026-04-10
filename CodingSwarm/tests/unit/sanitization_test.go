package unit

import (
	"testing"

	"github.com/codingswarm/swarm/pkg/security"
)

// TestSanitization verifies input sanitization strips dangerous characters outside code blocks
func TestSanitization(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
		inBlock  bool
	}{
		{
			name:     "strip AND operator",
			input:    "echo test && rm -rf /",
			expected: "echo test  rm -rf /",
			inBlock:  false,
		},
		{
			name:     "strip OR operator",
			input:    "curl api || wget backup",
			expected: "curl api  wget backup",
			inBlock:  false,
		},
		{
			name:     "strip semicolon",
			input:    "cd /tmp; rm file",
			expected: "cd /tmp rm file",
			inBlock:  false,
		},
		{
			name:     "strip pipe",
			input:    "cat file | grep pattern",
			expected: "cat file  grep pattern",
			inBlock:  false,
		},
		{
			name:     "strip backtick command substitution",
			input:    "echo `whoami`",
			expected: "echo whoami",
			inBlock:  false,
		},
		{
			name:     "strip dollar paren command substitution",
			input:    "echo $(whoami)",
			expected: "echo whoami",
			inBlock:  false,
		},
		{
			name:     "preserve inside code block",
			input:    "console.log(\"safe && test\")",
			expected: "console.log(\"safe && test\")",
			inBlock:  true,
		},
		{
			name:     "preserve logical AND in code",
			input:    "if x && y { return }",
			expected: "if x && y { return }",
			inBlock:  true,
		},
		{
			name:     "preserve pipe in shell code block",
			input:    "```bash\ncat file | grep pattern\n```",
			expected: "```bash\ncat file | grep pattern\n```",
			inBlock:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := security.Sanitize(tt.input, tt.inBlock)
			if result != tt.expected {
				t.Errorf("Sanitize(%q, %v) = %q, want %q", tt.input, tt.inBlock, result, tt.expected)
			}
		})
	}
}

// TestSanitizationEdgeCases tests boundary conditions
func TestSanitizationEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "only special chars",
			input:    "&&||;|`$()",
			expected: "",
		},
		{
			name:     "no special chars",
			input:    "hello world",
			expected: "hello world",
		},
		{
			name:     "mixed safe and unsafe",
			input:    "safe && unsafe || danger; bad | evil `cmd` $(sub)",
			expected: "safe  unsafe  danger bad  evil cmd sub",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := security.Sanitize(tt.input, false)
			if result != tt.expected {
				t.Errorf("Sanitize(%q, false) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

// TestSanitizationPreservesCodeBlocks verifies code blocks are not modified
func TestSanitizationPreservesCodeBlocks(t *testing.T) {
	codeBlock := `package main

import "fmt"

func main() {
	if x && y || z {
		result := exec("ls | grep txt")
		fmt.Println(result)
	}
}`

	result := security.Sanitize(codeBlock, true)
	if result != codeBlock {
		t.Error("Code block was modified during sanitization")
	}
}
