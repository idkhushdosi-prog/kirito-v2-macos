package ipc

import (
	"encoding/json"
	"net/http"
	"sync"

	"CodingSwarm/pkg/orchestrator"
)

// StasisHandler handles pause/resume HTTP requests
type StasisHandler struct {
	orchestrator *orchestrator.Orchestrator
	mu           sync.Mutex
}

// NewStasisHandler creates a new stasis handler
func NewStasisHandler(orch *orchestrator.Orchestrator) *StasisHandler {
	return &StasisHandler{
		orchestrator: orch,
	}
}

// EngageStasisRequest represents a request to engage stasis
type EngageStasisRequest struct {
	TaskID  string `json:"task_id,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// ResumeStasisRequest represents a request to resume from stasis
type ResumeStasisRequest struct {
	SessionID string `json:"session_id,omitempty"`
}

// HandleEngage handles POST /api/v1/stasis/engage
func (h *StasisHandler) HandleEngage(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req EngageStasisRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// Empty body is OK, use defaults
		req = EngageStasisRequest{}
	}

	// Call orchestrator to engage stasis
	if err := h.orchestrator.EngageStasis(req.TaskID, req.Reason); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Broadcast stasis event to all WebSocket clients
	response := map[string]interface{}{
		"status":      "success",
		"message":     "Stasis engaged - RAM evacuated",
		"stasis_event": "engaged",
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// HandleResume handles POST /api/v1/stasis/resume
func (h *StasisHandler) HandleResume(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ResumeStasisRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		req = ResumeStasisRequest{}
	}

	// Call orchestrator to resume from stasis
	taskID, err := h.orchestrator.ResumeStasis(req.SessionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Broadcast resume event to all WebSocket clients
	response := map[string]interface{}{
		"status":       "success",
		"message":      "Session resumed - Context restored",
		"stasis_event": "resumed",
		"task_id":      taskID,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// HandleStasisStatus handles GET /api/v1/stasis/status
func (h *StasisHandler) HandleStasisStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	status := h.orchestrator.GetStasisStatus()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}
