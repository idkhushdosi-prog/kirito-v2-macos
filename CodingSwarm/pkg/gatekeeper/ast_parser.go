package gatekeeper

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// ASTParser performs syntax validation for multiple languages
type ASTParser struct {
	fset *token.FileSet
}

// NewASTParser creates a new AST parser
func NewASTParser() *ASTParser {
	return &ASTParser{
		fset: token.NewFileSet(),
	}
}

// ValidationResult contains the result of syntax validation
type ValidationResult struct {
	Pass   bool   `json:"pass"`
	Reason string `json:"reason,omitempty"`
	Line   int    `json:"line,omitempty"`
	Token  string `json:"token,omitempty"`
}

// ValidateGo validates Go code syntax
func (p *ASTParser) ValidateGo(code string) ValidationResult {
	// Parse the code
	_, err := parser.ParseFile(p.fset, "main.go", code, parser.AllErrors)
	if err != nil {
		errStr := err.Error()
		
		// Extract line number and reason from error message
		parts := strings.Split(errStr, ":")
		if len(parts) >= 3 {
			var line int
			fmt.Sscanf(parts[1], "%d", &line)
			
			reason := strings.TrimSpace(strings.Join(parts[2:], ":"))
			token := ""
			if len(parts) > 3 {
				token = strings.TrimSpace(parts[3])
			}
			
			return ValidationResult{
				Pass:   false,
				Reason: reason,
				Line:   line,
				Token:  token,
			}
		}
		
		return ValidationResult{
			Pass:   false,
			Reason: errStr,
		}
	}
	
	return ValidationResult{Pass: true}
}

// ValidatePython validates Python code syntax using basic checks
func (p *ASTParser) ValidatePython(code string) ValidationResult {
	lines := strings.Split(code, "\n")
	
	// Track brackets and indentation
	parenCount := 0
	bracketCount := 0
	braceCount := 0
	inString := false
	stringChar := rune(0)
	
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		
		// Skip empty lines and comments
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		
		for _, char := range line {
			// Handle strings
			if char == '"' || char == '\'' {
				if !inString {
					inString = true
					stringChar = char
				} else if char == stringChar {
					inString = false
					stringChar = 0
				}
				continue
			}
			
			if inString {
				continue
			}
			
			// Count brackets
			switch char {
			case '(':
				parenCount++
			case ')':
				parenCount--
				if parenCount < 0 {
					return ValidationResult{
						Pass:   false,
						Reason: "unmatched closing parenthesis",
						Line:   i + 1,
						Token:  ")",
					}
				}
			case '[':
				bracketCount++
			case ']':
				bracketCount--
				if bracketCount < 0 {
					return ValidationResult{
						Pass:   false,
						Reason: "unmatched closing bracket",
						Line:   i + 1,
						Token:  "]",
					}
				}
			case '{':
				braceCount++
			case '}':
				braceCount--
				if braceCount < 0 {
					return ValidationResult{
						Pass:   false,
						Reason: "unmatched closing brace",
						Line:   i + 1,
						Token:  "}",
					}
				}
			}
		}
	}
	
	// Check for unclosed brackets
	if parenCount != 0 {
		return ValidationResult{
			Pass:   false,
			Reason: fmt.Sprintf("unclosed parenthesis (count: %d)", parenCount),
			Line:   len(lines),
			Token:  "(",
		}
	}
	
	if bracketCount != 0 {
		return ValidationResult{
			Pass:   false,
			Reason: fmt.Sprintf("unclosed bracket (count: %d)", bracketCount),
			Line:   len(lines),
			Token:  "[",
		}
	}
	
	if braceCount != 0 {
		return ValidationResult{
			Pass:   false,
			Reason: fmt.Sprintf("unclosed brace (count: %d)", braceCount),
			Line:   len(lines),
			Token:  "{",
		}
	}
	
	// Check for basic Python syntax issues
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		
		// Check for colon after control structures
		if strings.HasSuffix(trimmed, ":") {
			// Valid control structure
			continue
		}
		
		// Check for common keywords that need colons
		keywords := []string{"if ", "elif ", "else ", "for ", "while ", "def ", "class ", "try ", "except", "finally ", "with "}
		for _, kw := range keywords {
			if strings.HasPrefix(trimmed, kw) && !strings.HasSuffix(trimmed, ":") {
				// Check if it's a one-liner (valid)
				if !strings.Contains(trimmed, "\n") {
					return ValidationResult{
						Pass:   false,
						Reason: fmt.Sprintf("missing colon after %s", strings.TrimSpace(kw)),
						Line:   i + 1,
						Token:  kw,
					}
				}
			}
		}
	}
	
	return ValidationResult{Pass: true}
}

// ValidateTypeScript validates TypeScript/JavaScript code syntax
func (p *ASTParser) ValidateTypeScript(code string) ValidationResult {
	lines := strings.Split(code, "\n")
	
	// Track brackets and braces
	parenCount := 0
	bracketCount := 0
	braceCount := 0
	inString := false
	stringChar := rune(0)
	inComment := false
	inMultiLineComment := false
	
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		
		// Skip empty lines
		if trimmed == "" {
			continue
		}
		
		// Check for single-line comments
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		
		for j, char := range line {
			// Check for comment start/end
			if j < len(line)-1 {
				nextChar := rune(line[j+1])
				if char == '/' && nextChar == '*' && !inString {
					inMultiLineComment = true
					continue
				}
				if char == '*' && nextChar == '/' && inMultiLineComment {
					inMultiLineComment = false
					continue
				}
			}
			
			if inMultiLineComment {
				continue
			}
			
			// Handle strings
			if char == '"' || char == '\'' || char == '`' {
				if !inString {
					inString = true
					stringChar = char
				} else if char == stringChar {
					// Check for escape character
					if j > 0 && rune(line[j-1]) != '\\' {
						inString = false
						stringChar = 0
					}
				}
				continue
			}
			
			if inString {
				continue
			}
			
			// Count brackets
			switch char {
			case '(':
				parenCount++
			case ')':
				parenCount--
				if parenCount < 0 {
					return ValidationResult{
						Pass:   false,
						Reason: "unmatched closing parenthesis",
						Line:   i + 1,
						Token:  ")",
					}
				}
			case '[':
				bracketCount++
			case ']':
				bracketCount--
				if bracketCount < 0 {
					return ValidationResult{
						Pass:   false,
						Reason: "unmatched closing bracket",
						Line:   i + 1,
						Token:  "]",
					}
				}
			case '{':
				braceCount++
			case '}':
				braceCount--
				if braceCount < 0 {
					return ValidationResult{
						Pass:   false,
						Reason: "unmatched closing brace",
						Line:   i + 1,
						Token:  "}",
					}
				}
			}
		}
	}
	
	// Check for unclosed brackets
	if parenCount != 0 {
		return ValidationResult{
			Pass:   false,
			Reason: fmt.Sprintf("unclosed parenthesis (count: %d)", parenCount),
			Line:   len(lines),
			Token:  "(",
		}
	}
	
	if bracketCount != 0 {
		return ValidationResult{
			Pass:   false,
			Reason: fmt.Sprintf("unclosed bracket (count: %d)", bracketCount),
			Line:   len(lines),
			Token:  "[",
		}
	}
	
	if braceCount != 0 {
		return ValidationResult{
			Pass:   false,
			Reason: fmt.Sprintf("unclosed brace (count: %d)", braceCount),
			Line:   len(lines),
			Token:  "{",
		}
	}
	
	return ValidationResult{Pass: true}
}

// Validate performs language-specific validation
func (p *ASTParser) Validate(lang string, code string) ValidationResult {
	switch lang {
	case "go":
		return p.ValidateGo(code)
	case "python", "py":
		return p.ValidatePython(code)
	case "typescript", "ts", "javascript", "js":
		return p.ValidateTypeScript(code)
	default:
		return ValidationResult{
			Pass:   false,
			Reason: fmt.Sprintf("unsupported language: %s", lang),
		}
	}
}

// FormatResult formats validation result as PASS or FAIL string
func (p *ASTParser) FormatResult(result ValidationResult) string {
	if result.Pass {
		return "PASS"
	}
	
	if result.Line > 0 && result.Token != "" {
		return fmt.Sprintf("FAIL: [%s, line %d, token: %s]", result.Reason, result.Line, result.Token)
	} else if result.Line > 0 {
		return fmt.Sprintf("FAIL: [%s, line %d]", result.Reason, result.Line)
	}
	
	return fmt.Sprintf("FAIL: [%s]", result.Reason)
}
