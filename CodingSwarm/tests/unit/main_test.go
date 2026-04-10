package unit

import (
	"testing"

	"github.com/codingswarm/swarm/pkg/orchestrator"
)

// TestMain verifies the orchestrator initializes correctly
func TestMain(t *testing.T) {
	orch, err := orchestrator.New()
	if err != nil {
		t.Fatalf("Failed to create orchestrator: %v", err)
	}

	if orch == nil {
		t.Fatal("Orchestrator should not be nil")
	}

	if orch.TaskQueue == nil {
		t.Error("TaskQueue should be initialized")
	}

	if orch.SkillLoader == nil {
		t.Error("SkillLoader should be initialized")
	}
}

// TestTaskRouting verifies tasks are routed to correct agents
func TestTaskRouting(t *testing.T) {
	tests := []struct {
		name          string
		userRequest   string
		expectedAgent string
	}{
		{
			name:          "frontend request",
			userRequest:   "Create a React component for user login",
			expectedAgent: "DEV-FE",
		},
		{
			name:          "backend request",
			userRequest:   "Build a REST API with Go",
			expectedAgent: "DEV-BE",
		},
		{
			name:          "database request",
			userRequest:   "Design a PostgreSQL schema for users",
			expectedAgent: "DB-ARCH",
		},
		{
			name:          "security request",
			userRequest:   "Audit this code for vulnerabilities",
			expectedAgent: "SEC-AUD",
		},
		{
			name:          "architecture request",
			userRequest:   "Design microservices architecture",
			expectedAgent: "ENG-ARC",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agentID := orchestrator.RouteTask(tt.userRequest)
			if agentID != tt.expectedAgent {
				t.Errorf("RouteTask(%q) = %q, want %q", tt.userRequest, agentID, tt.expectedAgent)
			}
		})
	}
}
