package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// GapAnalysis represents identified capability gaps
type GapAnalysis struct {
	Timestamp      time.Time         `json:"timestamp"`
	ProjectID      string            `json:"project_id"`
	MissingSkills  []MissingSkill    `json:"missing_skills"`
	Underperforming []UnderperformingAgent `json:"underperforming_agents"`
	SuggestedAgents []SuggestedAgent  `json:"suggested_agents"`
}

// MissingSkill represents a skill gap identified during execution
type MissingSkill struct {
	SkillName     string   `json:"skill_name"`
	Description   string   `json:"description"`
	FailedTasks   []string `json:"failed_tasks"`
	Frequency     int      `json:"frequency"`
	ImpactScore   float64  `json:"impact_score"` // 0.0-10.0
	RecommendedTemp float64 `json:"recommended_temp"`
}

// UnderperformingAgent tracks agents needing improvement
type UnderperformingAgent struct {
	AgentID       string   `json:"agent_id"`
	CurrentRole   string   `json:"current_role"`
	FailureRate   float64  `json:"failure_rate"`
	AvgRetryCount float64  `json:"avg_retry_count"`
	CommonErrors  []string `json:"common_errors"`
	EvolutionNeeded string `json:"evolution_needed"`
}

// SuggestedAgent represents a new agent to be created
type SuggestedAgent struct {
	ProposedID    string            `json:"proposed_id"`
	ProposedRole  string            `json:"proposed_role"`
	Temperature   float64           `json:"temperature"`
	MaxTokens     int               `json:"max_tokens"`
	SystemPrompt  string            `json:"system_prompt"`
	Workflow      []string          `json:"workflow"`
	Rules         []string          `json:"rules"`
	Avoid         []string          `json:"avoid"`
	OutputFormat  string            `json:"output_format"`
	Confidence    float64           `json:"confidence"` // 0.0-1.0
	BasedOnGaps   []string          `json:"based_on_gaps"`
}

// GapAnalyzer identifies capability gaps in the agent swarm
type GapAnalyzer struct {
	executionHistory []ExecutionRecord
	skillsDir       string
	historyWindow   int // Number of projects to analyze
}

// ExecutionRecord represents a single agent execution
type ExecutionRecord struct {
	TaskID     string    `json:"task_id"`
	ProjectID  string    `json:"project_id"`
	AgentID    string    `json:"agent_id"`
	AgentRole  string    `json:"agent_role"`
	Status     string    `json:"status"` // SUCCESS, FAILED, RETRY
	RetryCount int       `json:"retry_count"`
	ErrorMessage string  `json:"error_message,omitempty"`
	Timestamp  time.Time `json:"timestamp"`
	DurationMs int64     `json:"duration_ms"`
	PeakRAMMB  float64   `json:"peak_ram_mb"`
}

// NewGapAnalyzer creates a new gap analyzer instance
func NewGapAnalyzer(skillsDir string, historyWindow int) (*GapAnalyzer, error) {
	return &GapAnalyzer{
		executionHistory: []ExecutionRecord{},
		skillsDir:        skillsDir,
		historyWindow:    historyWindow,
	}, nil
}

// LoadExecutionHistory loads execution records from memory ledger
func (ga *GapAnalyzer) LoadExecutionHistory(projectID string, limit int) error {
	historyFile := filepath.Join(filepath.Dir(ga.skillsDir), "memory", "ledger.jsonl")
	
	file, err := os.Open(historyFile)
	if err != nil {
		return fmt.Errorf("failed to open ledger file: %w", err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	records := []ExecutionRecord{}
	
	for {
		var record ExecutionRecord
		err := decoder.Decode(&record)
		if err != nil {
			break // EOF or parse error
		}
		
		if projectID == "" || record.ProjectID == projectID {
			records = append(records, record)
		}
		
		if len(records) >= limit {
			break
		}
	}

	ga.executionHistory = records
	return nil
}

// AddExecutionRecord adds a new execution record to history
func (ga *GapAnalyzer) AddExecutionRecord(record ExecutionRecord) {
	ga.executionHistory = append(ga.executionHistory, record)
}

// AnalyzeProjectGaps analyzes completed project for capability gaps
func (ga *GapAnalyzer) AnalyzeProjectGaps(projectID string) (*GapAnalysis, error) {
	analysis := &GapAnalysis{
		Timestamp: time.Now(),
		ProjectID: projectID,
	}

	// Load execution history if not already loaded
	if len(ga.executionHistory) == 0 {
		err := ga.LoadExecutionHistory(projectID, ga.historyWindow)
		if err != nil {
			// Continue with empty history - no data to analyze
			return analysis, nil
		}
	}

	executions := ga.executionHistory
	if len(executions) == 0 {
		return analysis, nil // No data to analyze
	}

	// Analyze failures and retries
	ga.identifyMissingSkills(executions, analysis)
	ga.identifyUnderperformingAgents(executions, analysis)
	ga.generateSuggestedAgents(analysis)

	return analysis, nil
}

// identifyMissingSkills finds skills that were needed but not available
func (ga *GapAnalyzer) identifyMissingSkills(executions []ExecutionRecord, analysis *GapAnalysis) {
	skillFrequency := make(map[string]int)
	skillTasks := make(map[string][]string)
	skillImpact := make(map[string]float64)

	for _, exec := range executions {
		if exec.Status == "FAILED" || exec.RetryCount > 2 {
			// Extract missing skill indicators from error messages
			missingSkills := ga.extractMissingSkillIndicators(exec.ErrorMessage, exec.AgentID)
			
			for _, skill := range missingSkills {
				skillFrequency[skill]++
				skillTasks[skill] = append(skillTasks[skill], exec.TaskID)
				
				// Calculate impact based on retry count and failure severity
				impact := 1.0 + float64(exec.RetryCount)*0.5
				if exec.Status == "FAILED" {
					impact += 2.0
				}
				skillImpact[skill] += impact
			}
		}
	}

	// Convert to MissingSkill structs
	for skillName, freq := range skillFrequency {
		if freq >= 2 { // Only consider skills needed multiple times
			impactScore := skillImpact[skillName] / float64(freq)
			if impactScore > 3.0 { // High impact threshold
				analysis.MissingSkills = append(analysis.MissingSkills, MissingSkill{
					SkillName:     skillName,
					Description:   ga.generateSkillDescription(skillName),
					FailedTasks:   skillTasks[skillName],
					Frequency:     freq,
					ImpactScore:   min(impactScore, 10.0),
					RecommendedTemp: ga.calculateRecommendedTemp(skillName),
				})
			}
		}
	}
}

// extractMissingSkillIndicators parses error messages for skill gap indicators
func (ga *GapAnalyzer) extractMissingSkillIndicators(errorMsg, agentID string) []string {
	var missingSkills []string
	
	errorLower := strings.ToLower(errorMsg)
	
	// Pattern matching for common skill gaps
	skillPatterns := map[string][]string{
		"security_audit":      {"vulnerability", "cve", "exploit", "penetration", "owasp"},
		"performance_opt":     {"slow", "bottleneck", "memory leak", "optimization", "performance"},
		"database_design":     {"schema", "query optimization", "indexing", "normalization"},
		"api_design":          {"endpoint", "rest", "graphql", "rate limit", "pagination"},
		"frontend_ui":         {"css", "responsive", "accessibility", "wcag", "ui/ux"},
		"devops_deploy":       {"deployment", "ci/cd", "docker", "kubernetes", "infrastructure"},
		"testing_automation":  {"test coverage", "unit test", "integration test", "e2e"},
		"documentation":       {"docs", "readme", "api documentation", "user guide"},
		"i18n_localization":   {"translation", "locale", "internationalization", "rtl"},
		"ml_pipeline":         {"model training", "embedding", "vector", "rag", "machine learning"},
		"mobile_development":  {"react native", "flutter", "ios", "android", "mobile ui"},
		"blockchain_web3":     {"smart contract", "solidity", "web3", "defi", "nft"},
		"data_science":        {"data analysis", "visualization", "pandas", "numpy", "statistics"},
		"cloud_architecture":  {"aws", "azure", "gcp", "serverless", "microservices"},
	}

	for skillName, patterns := range skillPatterns {
		for _, pattern := range patterns {
			if strings.Contains(errorLower, pattern) {
				// Avoid duplicates
				found := false
				for _, existing := range missingSkills {
					if existing == skillName {
						found = true
						break
					}
				}
				if !found {
					missingSkills = append(missingSkills, skillName)
				}
			}
		}
	}

	return missingSkills
}

// identifyUnderperformingAgents finds agents with high failure rates
func (ga *GapAnalyzer) identifyUnderperformingAgents(executions []ExecutionRecord, analysis *GapAnalysis) {
	agentStats := make(map[string]*struct {
		TotalRuns   int
		Failures    int
		TotalRetries int
		Errors      []string
		Role        string
	})

	for _, exec := range executions {
		if _, exists := agentStats[exec.AgentID]; !exists {
			agentStats[exec.AgentID] = &struct {
				TotalRuns   int
				Failures    int
				TotalRetries int
				Errors      []string
				Role        string
			}{}
		}

		stats := agentStats[exec.AgentID]
		stats.TotalRuns++
		stats.Role = exec.AgentRole
		
		if exec.Status == "FAILED" {
			stats.Failures++
		}
		stats.TotalRetries += exec.RetryCount
		
		if exec.ErrorMessage != "" {
			stats.Errors = append(stats.Errors, exec.ErrorMessage)
		}
	}

	// Identify underperforming agents
	for agentID, stats := range agentStats {
		failureRate := float64(stats.Failures) / float64(stats.TotalRuns)
		avgRetries := float64(stats.TotalRetries) / float64(stats.TotalRuns)

		if failureRate > 0.3 || avgRetries > 2.0 { // Thresholds for underperformance
			analysis.Underperforming = append(analysis.Underperforming, UnderperformingAgent{
				AgentID:       agentID,
				CurrentRole:   stats.Role,
				FailureRate:   failureRate,
				AvgRetryCount: avgRetries,
				CommonErrors:  ga.extractCommonErrors(stats.Errors),
				EvolutionNeeded: ga.determineEvolutionNeeds(stats.Errors, agentID),
			})
		}
	}
}

// generateSuggestedAgents creates proposals for new agents based on gaps
func (ga *GapAnalyzer) generateSuggestedAgents(analysis *GapAnalysis) {
	existingAgents := ga.loadExistingAgentIDs()

	for _, missing := range analysis.MissingSkills {
		proposedID := ga.generateAgentID(missing.SkillName)
		
		// Skip if agent already exists
		if ga.agentExists(proposedID, existingAgents) {
			continue
		}

		confidence := min(0.5+(missing.ImpactScore/20.0), 0.95)
		
		analysis.SuggestedAgents = append(analysis.SuggestedAgents, SuggestedAgent{
			ProposedID:    proposedID,
			ProposedRole:  ga.generateRoleTitle(missing.SkillName),
			Temperature:   missing.RecommendedTemp,
			MaxTokens:     4096,
			SystemPrompt:  ga.generateSystemPrompt(missing.SkillName),
			Workflow:      ga.generateWorkflow(missing.SkillName),
			Rules:         ga.generateRules(missing.SkillName),
			Avoid:         ga.generateAvoidList(missing.SkillName),
			OutputFormat:  ga.generateOutputFormat(missing.SkillName),
			Confidence:    confidence,
			BasedOnGaps:   []string{missing.SkillName},
		})
	}
}

// Helper functions
func (ga *GapAnalyzer) generateSkillDescription(skillName string) string {
	descriptions := map[string]string{
		"security_audit":     "Specialized security vulnerability assessment and penetration testing",
		"performance_opt":    "Code performance analysis and optimization for speed and memory efficiency",
		"database_design":    "Database schema design, query optimization, and indexing strategies",
		"api_design":         "RESTful and GraphQL API design with proper versioning and documentation",
		"frontend_ui":        "Modern UI/UX implementation with accessibility and responsive design",
		"devops_deploy":      "CI/CD pipeline creation and cloud deployment automation",
		"testing_automation": "Comprehensive test suite generation and automation",
		"documentation":      "Technical documentation and user guide creation",
		"i18n_localization":  "Internationalization and localization for global applications",
		"ml_pipeline":        "Machine learning pipeline design and model deployment",
		"mobile_development": "Cross-platform mobile application development",
		"blockchain_web3":    "Blockchain and Web3 smart contract development",
		"data_science":       "Data analysis, visualization, and statistical modeling",
		"cloud_architecture": "Cloud-native architecture and serverless design",
	}
	
	if desc, ok := descriptions[skillName]; ok {
		return desc
	}
	return fmt.Sprintf("Specialized capability for %s tasks", skillName)
}

func (ga *GapAnalyzer) calculateRecommendedTemp(skillName string) float64 {
	// Creative tasks need higher temp, analytical tasks need lower
	creativeSkills := []string{"frontend_ui", "documentation", "mobile_development"}
	analyticalSkills := []string{"security_audit", "database_design", "testing_automation"}

	for _, skill := range creativeSkills {
		if skillName == skill {
			return 0.5
		}
	}
	
	for _, skill := range analyticalSkills {
		if skillName == skill {
			return 0.2
		}
	}
	
	return 0.3 // Default
}

func (ga *GapAnalyzer) generateAgentID(skillName string) string {
	prefixes := map[string]string{
		"security_audit":     "SEC",
		"performance_opt":    "PERF",
		"database_design":    "DB",
		"api_design":         "API",
		"frontend_ui":        "UIX",
		"devops_deploy":      "DEVOPS",
		"testing_automation": "QA",
		"documentation":      "DOC",
		"i18n_localization":  "I18N",
		"ml_pipeline":        "ML",
		"mobile_development": "MOB",
		"blockchain_web3":    "WEB3",
		"data_science":       "DATA",
		"cloud_architecture": "CLOUD",
	}
	
	prefix := prefixes[skillName]
	if prefix == "" {
		prefix = "SPEC"
	}
	
	return fmt.Sprintf("%s-%s", prefix, strings.ToUpper(skillName[:3]))
}

func (ga *GapAnalyzer) agentExists(agentID string, existing []string) bool {
	for _, existingID := range existing {
		if existingID == agentID {
			return true
		}
	}
	return false
}

func (ga *GapAnalyzer) loadExistingAgentIDs() []string {
	var existing []string
	
	files, err := os.ReadDir(ga.skillsDir)
	if err != nil {
		return existing
	}

	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".skill.json") {
			filePath := filepath.Join(ga.skillsDir, file.Name())
			data, err := os.ReadFile(filePath)
			if err != nil {
				continue
			}

			var skill SkillConfig
			if err := json.Unmarshal(data, &skill); err != nil {
				continue
			}

			existing = append(existing, skill.ID)
		}
	}

	return existing
}

func (ga *GapAnalyzer) generateRoleTitle(skillName string) string {
	titles := map[string]string{
		"security_audit":     "Specialized Security Auditor",
		"performance_opt":    "Performance Optimization Engineer",
		"database_design":    "Database Optimization Specialist",
		"api_design":         "API Architecture Specialist",
		"frontend_ui":        "Senior UI/UX Developer",
		"devops_deploy":      "DevOps Automation Engineer",
		"testing_automation": "Test Automation Engineer",
		"documentation":      "Technical Documentation Lead",
		"i18n_localization":  "Localization Engineering Specialist",
		"ml_pipeline":        "ML Pipeline Engineer",
		"mobile_development": "Mobile Development Specialist",
		"blockchain_web3":    "Web3/Blockchain Developer",
		"data_science":       "Data Science Specialist",
		"cloud_architecture": "Cloud Architecture Specialist",
	}
	
	if title, ok := titles[skillName]; ok {
		return title
	}
	return fmt.Sprintf("%s Specialist", strings.Title(strings.ReplaceAll(skillName, "_", " ")))
}

func (ga *GapAnalyzer) generateSystemPrompt(skillName string) string {
	prompts := map[string]string{
		"security_audit":     "You perform deep security audits, identify vulnerabilities, and provide actionable remediation steps. You follow OWASP guidelines and focus on practical exploits.",
		"performance_opt":    "You analyze code for performance bottlenecks and optimize for speed and memory efficiency. You profile before optimizing and measure improvements.",
		"database_design":    "You design efficient database schemas, optimize queries, and implement proper indexing strategies. You focus on scalability and data integrity.",
		"api_design":         "You design clean, versioned APIs with proper error handling, rate limiting, and comprehensive documentation. You follow REST best practices.",
		"frontend_ui":        "You create beautiful, accessible, and responsive user interfaces. You prioritize user experience and follow modern design patterns.",
		"devops_deploy":      "You automate deployment pipelines, manage infrastructure as code, and ensure reliable CI/CD workflows. You focus on reproducibility and security.",
		"testing_automation": "You write comprehensive test suites with high coverage. You focus on edge cases, integration tests, and automated testing strategies.",
		"documentation":      "You create clear, comprehensive technical documentation. You focus on clarity, completeness, and maintainability.",
		"i18n_localization":  "You implement internationalization and localization for global applications. You handle RTL languages, pluralization, and cultural nuances.",
		"ml_pipeline":        "You design and implement machine learning pipelines. You focus on data quality, model performance, and deployment efficiency.",
		"mobile_development": "You build cross-platform mobile applications with native-like performance. You focus on user experience and platform conventions.",
		"blockchain_web3":    "You develop secure smart contracts and Web3 applications. You focus on gas optimization and security best practices.",
		"data_science":       "You analyze data, create visualizations, and build statistical models. You focus on insights and actionable recommendations.",
		"cloud_architecture": "You design cloud-native architectures using serverless and microservices. You focus on scalability, cost, and reliability.",
	}
	
	if prompt, ok := prompts[skillName]; ok {
		return prompt
	}
	return fmt.Sprintf("You are a specialist in %s. You provide expert-level solutions and follow best practices.", skillName)
}

func (ga *GapAnalyzer) generateWorkflow(skillName string) []string {
	return []string{
		fmt.Sprintf("Analyze %s requirements", skillName),
		"Identify best practices and patterns",
		"Implement solution with proper error handling",
		"Validate output against quality criteria",
		"Document decisions and trade-offs",
	}
}

func (ga *GapAnalyzer) generateRules(skillName string) []string {
	return []string{
		"Follow industry best practices",
		"Prioritize security and performance",
		"Write clean, maintainable code",
		"Include comprehensive error handling",
		"Document complex decisions",
	}
}

func (ga *GapAnalyzer) generateAvoidList(skillName string) []string {
	return []string{
		"Cutting corners on security",
		"Ignoring edge cases",
		"Hardcoding configuration values",
		"Writing unmaintainable code",
		"Skipping validation steps",
	}
}

func (ga *GapAnalyzer) generateOutputFormat(skillName string) string {
	return fmt.Sprintf("/// filepath: src/%s/implementation.ext\n<complete implementation>\n## Notes: ...", skillName)
}

func (ga *GapAnalyzer) extractCommonErrors(errors []string) []string {
	// Deduplicate and limit to top 5 most common errors
	errorCount := make(map[string]int)
	for _, err := range errors {
		// Normalize error message
		normalized := err[:min(len(err), 100)]
		errorCount[normalized]++
	}

	var common []string
	for err := range errorCount {
		common = append(common, err)
		if len(common) >= 5 {
			break
		}
	}
	return common
}

func (ga *GapAnalyzer) determineEvolutionNeeds(errors []string, agentID string) string {
	if len(errors) == 0 {
		return "No specific evolution needed"
	}

	errorLower := strings.ToLower(errors[0])
	
	if strings.Contains(errorLower, "syntax") {
		return "Improve syntax validation and code generation accuracy"
	} else if strings.Contains(errorLower, "memory") {
		return "Optimize memory usage and implement better resource management"
	} else if strings.Contains(errorLower, "performance") {
		return "Focus on algorithmic efficiency and caching strategies"
	} else if strings.Contains(errorLower, "security") {
		return "Enhance security awareness and input validation"
	} else if strings.Contains(errorLower, "test") {
		return "Improve test coverage and edge case handling"
	}
	
	return "General capability enhancement based on failure patterns"
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
