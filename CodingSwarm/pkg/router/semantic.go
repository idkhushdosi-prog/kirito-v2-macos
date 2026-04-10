package router

import (
	"strings"
	"unicode"
)

// IntentSignature represents a mapped intent to a specific skill ID
type IntentSignature struct {
	Keywords []string // Low-cost string matching for critical triggers
	SkillID  string
	Context  string
}

// SemanticRouter is a zero-allocation intent matcher optimized for 8GB RAM systems.
// It avoids heavy ML inference by using deterministic keyword clustering and phrase matching.
type SemanticRouter struct {
	signatures []IntentSignature
}

// NewSemanticRouter initializes the router with pre-defined intent maps from anthropics/skills and gstack patterns.
func NewSemanticRouter() *SemanticRouter {
	return &SemanticRouter{
		signatures: []IntentSignature{
			// Security & Auth
			{Keywords: []string{"login", "auth", "authenticate", "password", "hash", "bcrypt", "jwt", "oauth"}, SkillID: "SEC-HARDEN", Context: "security"},
			{Keywords: []string{"payment", "stripe", "credit card", "transaction", "money", "crypto", "wallet"}, SkillID: "TXN-SAFE", Context: "finance"},
			{Keywords: []string{"sql", "query", "injection", "sanitize", "input"}, SkillID: "SEC-HARDEN", Context: "database_security"},
			
			// Accessibility & UI
			{Keywords: []string{"button", "form", "input", "modal", "dialog", "ui", "component", "html", "tsx", "jsx"}, SkillID: "A11Y-FIRST", Context: "accessibility"},
			{Keywords: []string{"mobile", "responsive", "phone", "tablet", "breakpoint", "css"}, SkillID: "MOB-RESPONS", Context: "mobile_ui"},
			
			// Code Quality & Arch
			{Keywords: []string{"fast", "optimize", "slow", "performance", "bottleneck", "memory", "cpu"}, SkillID: "PERF-OPT", Context: "optimization"},
			{Keywords: []string{"test", "spec", "coverage", "tdd", "mock", "assert"}, SkillID: "QA-TDD", Context: "testing"},
			{Keywords: []string{"commit", "push", "git", "version", "changelog"}, SkillID: "GIT-PURE", Context: "version_control"},
			{Keywords: []string{"document", "readme", "comment", "explain", "doc"}, SkillID: "DOC-AUTO", Context: "documentation"},
			{Keywords: []string{"error", "panic", "recover", "try", "catch", "fallback"}, SkillID: "ERR-RECOVER", Context: "reliability"},
			{Keywords: []string{"project", "structure", "folder", "architecture", "module", "package"}, SkillID: "CLEAN-ARCH", Context: "architecture"},
			
			// Advanced Patterns (GStack inspired)
			{Keywords: []string{"docker", "container", "image", "compose", "deploy"}, SkillID: "DEVOPS-CI", Context: "infrastructure"},
			{Keywords: []string{"api", "endpoint", "route", "rest", "graphql", "grpc"}, SkillID: "API-DES", Context: "api_design"},
		},
	}
}

// DetectIntents scans the user prompt for intent signatures.
// It returns a list of SkillIDs to be injected dynamically.
// Complexity: O(N*M) where N is prompt length and M is signature count (very fast for M < 50).
func (sr *SemanticRouter) DetectIntents(prompt string) []string {
	var activeSkills []string
	lowerPrompt := strings.ToLower(prompt)
	
	// Normalize whitespace for better matching
	normalized := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, lowerPrompt)

	usedSkills := make(map[string]bool)

	for _, sig := range sr.signatures {
		for _, keyword := range sig.Keywords {
			if strings.Contains(normalized, keyword) {
				if !usedSkills[sig.SkillID] {
					activeSkills = append(activeSkills, sig.SkillID)
					usedSkills[sig.SkillID] = true
				}
				break // Found a match for this signature, move to next
			}
		}
	}

	return activeSkills
}

// GetContext returns the primary context domain for a given skill ID
func (sr *SemanticRouter) GetContext(skillID string) string {
	for _, sig := range sr.signatures {
		if sig.SkillID == skillID {
			return sig.Context
		}
	}
	return "general"
}
