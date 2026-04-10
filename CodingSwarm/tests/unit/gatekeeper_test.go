package unit

import (
	"strings"
	"testing"

	"github.com/codingswarm/swarm/pkg/gatekeeper"
)

// TestAstGatekeeper verifies Go syntax validation
func TestAstGatekeeper(t *testing.T) {
	tests := []struct {
		name     string
		code     string
		expected string // "PASS" or starts with "FAIL:"
	}{
		{
			name: "valid Go program",
			code: `package main

import "fmt"

func main() {
	fmt.Println("Hello, World!")
}`,
			expected: "PASS",
		},
		{
			name: "missing closing brace",
			code: `package main

func main() { fmt.Println("hi"`,
			expected: "FAIL:",
		},
		{
			name: "missing package declaration",
			code: `func main() {
	fmt.Println("no package")
}`,
			expected: "FAIL:",
		},
		{
			name: "invalid import syntax",
			code: `package main

import (
	"fmt"
	"os
)

func main() {}`,
			expected: "FAIL:",
		},
		{
			name: "unclosed string literal",
			code: `package main

func main() {
	s := "unclosed
}`,
			expected: "FAIL:",
		},
		{
			name: "valid with multiple functions",
			code: `package main

func add(a, b int) int {
	return a + b
}

func main() {
	result := add(2, 3)
	println(result)
}`,
			expected: "PASS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := gatekeeper.ValidateGoSyntax(tt.code)
			
			if tt.expected == "PASS" {
				if result != "PASS" {
					t.Errorf("ValidateGoSyntax() = %q, want PASS", result)
				}
			} else {
				if !strings.HasPrefix(result, "FAIL:") {
					t.Errorf("ValidateGoSyntax() = %q, want FAIL:...", result)
				}
			}
		})
	}
}

// TestAstGatekeeperPython verifies Python syntax validation
func TestAstGatekeeperPython(t *testing.T) {
	tests := []struct {
		name     string
		code     string
		expected string
	}{
		{
			name: "valid Python function",
			code: `def greet(name: str) -> str:
    return f"Hello, {name}!"

if __name__ == "__main__":
    print(greet("World"))`,
			expected: "PASS",
		},
		{
			name: "missing colon",
			code: `def greet(name: str) -> str
    return "Hello"`,
			expected: "FAIL:",
		},
		{
			name: "indentation error",
			code: `def greet():
return "Hello"`,
			expected: "FAIL:",
		},
		{
			name: "unclosed parenthesis",
			code: `print("Hello"`,
			expected: "FAIL:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := gatekeeper.ValidatePythonSyntax(tt.code)
			
			if tt.expected == "PASS" {
				if result != "PASS" {
					t.Errorf("ValidatePythonSyntax() = %q, want PASS", result)
				}
			} else {
				if !strings.HasPrefix(result, "FAIL:") {
					t.Errorf("ValidatePythonSyntax() = %q, want FAIL:...", result)
				}
			}
		})
	}
}

// TestAstGatekeeperTypeScript verifies TypeScript syntax validation
func TestAstGatekeeperTypeScript(t *testing.T) {
	tests := []struct {
		name     string
		code     string
		expected string
	}{
		{
			name: "valid TypeScript component",
			code: `import React from 'react';

interface Props {
  name: string;
}

const Greeting: React.FC<Props> = ({ name }) => {
  return <div>Hello, {name}!</div>;
};

export default Greeting;`,
			expected: "PASS",
		},
		{
			name: "missing closing tag",
			code: `const Component = () => {
  return <div>Hello
};`,
			expected: "FAIL:",
		},
		{
			name: "invalid type syntax",
			code: `interface Props {
  name string
}`,
			expected: "FAIL:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := gatekeeper.ValidateTypeScriptSyntax(tt.code)
			
			if tt.expected == "PASS" {
				if result != "PASS" {
					t.Errorf("ValidateTypeScriptSyntax() = %q, want PASS", result)
				}
			} else {
				if !strings.HasPrefix(result, "FAIL:") {
					t.Errorf("ValidateTypeScriptSyntax() = %q, want FAIL:...", result)
				}
			}
		})
	}
}

// TestAstGatekeeperDetailedError verifies error messages contain line and token info
func TestAstGatekeeperDetailedError(t *testing.T) {
	code := `package main

func main() {
	fmt.Println("missing close paren"
}`

	result := gatekeeper.ValidateGoSyntax(code)
	
	if !strings.Contains(result, "line") && !strings.Contains(result, "Line") {
		t.Error("Error message should contain line number information")
	}
}
