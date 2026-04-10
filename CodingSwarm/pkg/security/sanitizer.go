package security

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
)

// Sanitizer handles input sanitization for zero-trust security
type Sanitizer struct {
	dangerousPatterns []*regexp.Regexp
	codeBlockPattern  *regexp.Regexp
	maxLength         int
}

// SanitizationResult holds the result of sanitization
type SanitizationResult struct {
	Sanitized string   `json:"sanitized"`
	Stripped  []string `json:"stripped"`
	InCodeBlock bool   `json:"in_code_block"`
	Valid     bool     `json:"valid"`
	Error     string   `json:"error,omitempty"`
}

// NewSanitizer creates a new input sanitizer
func NewSanitizer(maxLength int) *Sanitizer {
	return &Sanitizer{
		dangerousPatterns: []*regexp.Regexp{
			regexp.MustCompile(`&&`),
			regexp.MustCompile(`\|\|`),
			regexp.MustCompile(`;`),
			regexp.MustCompile(`\|`),
			regexp.MustCompile("`"),
			regexp.MustCompile(`\$\(`),
			regexp.MustCompile(`\$\{`),
			regexp.MustCompile(`\n\s*rm\s+-rf\s+/`),
			regexp.MustCompile(`\n\s*curl.*\|\s*(bash|sh)`),
			regexp.MustCompile(`\n\s*wget.*\|\s*(bash|sh)`),
		},
		codeBlockPattern: regexp.MustCompile("```[\\s\\S]*?```"),
		maxLength:        maxLength,
	}
}

// Sanitize sanitizes user input while preserving code blocks
func (s *Sanitizer) Sanitize(input string) *SanitizationResult {
	result := &SanitizationResult{
		Stripped:  []string{},
		InCodeBlock: false,
		Valid:     true,
	}

	// Check length
	if len(input) > s.maxLength {
		result.Valid = false
		result.Error = fmt.Sprintf("input exceeds maximum length of %d characters", s.maxLength)
		return result
	}

	// Find all code blocks and preserve them
	codeBlocks := s.codeBlockPattern.FindAllStringIndex(input, -1)
	
	// Create a map of protected ranges
	protectedRanges := make(map[int]bool)
	for _, block := range codeBlocks {
		for i := block[0]; i < block[1]; i++ {
			protectedRanges[i] = true
		}
	}

	// Process input character by character
	var sanitized strings.Builder
	i := 0
	for i < len(input) {
		// Check if we're in a protected range
		if protectedRanges[i] {
			// Copy entire code block as-is
			for i < len(input) && protectedRanges[i] {
				sanitized.WriteByte(input[i])
				i++
			}
			continue
		}

		// Check for dangerous patterns
		dangerous := false
		for _, pattern := range s.dangerousPatterns {
			loc := pattern.FindStringIndex(input[i:])
			if loc != nil && loc[0] == 0 {
				// Pattern matches at current position
				match := pattern.FindString(input[i:])
				result.Stripped = append(result.Stripped, match)
				i += len(match)
				dangerous = true
				break
			}
		}

		if !dangerous {
			sanitized.WriteByte(input[i])
			i++
		}
	}

	result.Sanitized = sanitized.String()
	return result
}

// ContainsCodeBlock checks if input contains markdown code blocks
func (s *Sanitizer) ContainsCodeBlock(input string) bool {
	return s.codeBlockPattern.MatchString(input)
}

// ExtractCodeBlocks extracts all code blocks from input
func (s *Sanitizer) ExtractCodeBlocks(input string) []string {
	matches := s.codeBlockPattern.FindAllString(input, -1)
	return matches
}

// ValidateFileUpload validates an uploaded file
func (s *Sanitizer) ValidateFileUpload(filename string, content []byte, maxSize int) *SanitizationResult {
	result := &SanitizationResult{
		Valid: true,
	}

	// Check filename for path traversal
	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		result.Valid = false
		result.Error = "invalid filename: path traversal detected"
		return result
	}

	// Check file size
	if len(content) > maxSize {
		result.Valid = false
		result.Error = fmt.Sprintf("file exceeds maximum size of %d bytes", maxSize)
		return result
	}

	// Check for null bytes
	if bytesContains(content, 0) {
		result.Valid = false
		result.Error = "file contains null bytes"
		return result
	}

	// Check for shebang that might indicate executable
	if len(content) > 2 && content[0] == '#' && content[1] == '!' {
		// Allow shebang but flag it
		result.Stripped = append(result.Stripped, "shebang detected")
	}

	return result
}

// HashContent generates a SHA256 hash of content
func (s *Sanitizer) HashContent(content string) string {
	hash := sha256.Sum256([]byte(content))
	return fmt.Sprintf("%x", hash)
}

// ValidateRateLimit checks if request is within rate limits
func (s *Sanitizer) ValidateRateLimit(lastRequestTime int64, minIntervalSecs int64) bool {
	currentTime := getCurrentTime()
	return currentTime-lastRequestTime >= minIntervalSecs
}

// getCurrentTime returns current Unix timestamp
func getCurrentTime() int64 {
	return 0 // Placeholder - will use time.Now().Unix() in real implementation
}

// bytesContains checks if a byte slice contains a specific byte
func bytesContains(data []byte, b byte) bool {
	for _, c := range data {
		if c == b {
			return true
		}
	}
	return false
}

// SanitizeForShell removes shell metacharacters
func (s *Sanitizer) SanitizeForShell(input string) string {
	// Remove all shell metacharacters
	metaChars := []string{"&", "|", ";", "$", "`", "(", ")", "{", "}", "<", ">", "\\", "\n", "\r"}
	result := input
	for _, char := range metaChars {
		result = strings.ReplaceAll(result, char, "")
	}
	return result
}

// ValidateJSONInput validates JSON input structure
func (s *Sanitizer) ValidateJSONInput(input string) *SanitizationResult {
	result := &SanitizationResult{
		Valid: true,
	}

	// Check for balanced braces/brackets
	bracketCount := 0
	braceCount := 0
	inString := false
	escapeNext := false

	for _, c := range input {
		if escapeNext {
			escapeNext = false
			continue
		}

		if c == '\\' && inString {
			escapeNext = true
			continue
		}

		if c == '"' {
			inString = !inString
			continue
		}

		if inString {
			continue
		}

		switch c {
		case '[':
			bracketCount++
		case ']':
			bracketCount--
			if bracketCount < 0 {
				result.Valid = false
				result.Error = "unmatched closing bracket"
				return result
			}
		case '{':
			braceCount++
		case '}':
			braceCount--
			if braceCount < 0 {
				result.Valid = false
				result.Error = "unmatched closing brace"
				return result
			}
		}
	}

	if bracketCount != 0 {
		result.Valid = false
		result.Error = "unclosed bracket"
		return result
	}

	if braceCount != 0 {
		result.Valid = false
		result.Error = "unclosed brace"
		return result
	}

	return result
}

// RedactSensitiveData removes sensitive information from logs
func (s *Sanitizer) RedactSensitiveData(input string) string {
	// Redact common patterns
	patterns := []struct {
		re      *regexp.Regexp
		replacement string
	}{
		{regexp.MustCompile(`password["\']?\s*[:=]\s*["\']?[^"\'\s,]+`), "password=[REDACTED]"},
		{regexp.MustCompile(`token["\']?\s*[:=]\s*["\']?[^"\'\s,]+`), "token=[REDACTED]"},
		{regexp.MustCompile(`secret["\']?\s*[:=]\s*["\']?[^"\'\s,]+`), "secret=[REDACTED]"},
		{regexp.MustCompile(`api_key["\']?\s*[:=]\s*["\']?[^"\'\s,]+`), "api_key=[REDACTED]"},
		{regexp.MustCompile(`Bearer\s+[A-Za-z0-9\-_\.]+`), "Bearer [REDACTED]"},
	}

	result := input
	for _, p := range patterns {
		result = p.re.ReplaceAllString(result, p.replacement)
	}

	return result
}
