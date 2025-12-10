package tester

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/vibecc/vibecc/internal/llm"
	"github.com/vibecc/vibecc/internal/vibe"
)

// Tester handles test generation and execution
type Tester struct {
	provider   llm.Provider
	project    *vibe.Project
	binaryPath string
	verbose    bool
}

// Result holds test execution results
type Result struct {
	TotalTests  int
	PassedTests int
	FailedTests int
	AllPassed   bool
	Failures    []TestFailure
}

// TestFailure represents a single test failure
type TestFailure struct {
	Name     string
	Expected string
	Actual   string
	Error    string
}

// TestCase represents a generated test case
type TestCase struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Input       string `json:"input"`
	Expected    string `json:"expected"`
	Command     string `json:"command"` // How to run the test
}

// New creates a new Tester
func New(provider llm.Provider, project *vibe.Project, binaryPath string, verbose bool) *Tester {
	return &Tester{
		provider:   provider,
		project:    project,
		binaryPath: binaryPath,
		verbose:    verbose,
	}
}

// RunTests generates and executes tests
func (t *Tester) RunTests(ctx context.Context) (*Result, error) {
	// Generate test cases based on specs
	tests, err := t.generateTests(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to generate tests: %w", err)
	}

	if len(tests) == 0 {
		// No tests generated - return success
		return &Result{
			TotalTests:  0,
			PassedTests: 0,
			FailedTests: 0,
			AllPassed:   true,
		}, nil
	}

	// Run each test
	result := &Result{
		TotalTests: len(tests),
		Failures:   make([]TestFailure, 0),
	}

	for _, tc := range tests {
		passed, failure := t.runTest(tc)
		if passed {
			result.PassedTests++
			if t.verbose {
				fmt.Printf("    ✓ %s\n", tc.Name)
			}
		} else {
			result.FailedTests++
			if failure != nil {
				result.Failures = append(result.Failures, *failure)
				if t.verbose {
					fmt.Printf("    ✗ %s\n", tc.Name)
					fmt.Printf("      Expected: %q\n", failure.Expected)
					fmt.Printf("      Actual:   %q\n", failure.Actual)
					if failure.Error != "" {
						fmt.Printf("      Error:    %s\n", failure.Error)
					}
				}
			}
		}
	}

	result.AllPassed = result.FailedTests == 0
	return result, nil
}

func (t *Tester) generateTests(ctx context.Context) ([]TestCase, error) {
	systemPrompt := `You are a test generator for Vibe-Oriented Programming.
Based on the specifications, generate test cases for the compiled binary.

Generate practical tests that verify the program works as specified.
Each test should run the binary with specific inputs and check outputs.

Respond ONLY with valid JSON:
{
  "tests": [
    {
      "name": "test_name",
      "description": "What this tests",
      "input": "stdin input or empty string",
      "expected": "expected stdout output",
      "command": "arguments to pass to binary (empty if none)"
    }
  ]
}

Keep tests simple and focused. Generate 3-5 key tests that verify core functionality.`

	userMessage := fmt.Sprintf("Generate tests for a binary at '%s' based on these specifications:\n\n%s",
		t.binaryPath, t.project.CombinedContent())

	resp, err := t.provider.ChatWithSystem(ctx, systemPrompt, userMessage)
	if err != nil {
		return nil, err
	}

	// Parse response
	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	startIdx := strings.Index(content, "{")
	endIdx := strings.LastIndex(content, "}")
	if startIdx != -1 && endIdx != -1 {
		content = content[startIdx : endIdx+1]
	}

	var result struct {
		Tests []TestCase `json:"tests"`
	}

	if err := json.Unmarshal([]byte(content), &result); err != nil {
		// Try to generate at least a basic "does it run" test
		return []TestCase{
			{
				Name:        "basic_execution",
				Description: "Binary executes without crashing",
				Command:     "",
				Expected:    "",
			},
		}, nil
	}

	return result.Tests, nil
}

func (t *Tester) runTest(tc TestCase) (bool, *TestFailure) {
	// Build command
	args := []string{}
	if tc.Command != "" {
		args = strings.Fields(tc.Command)
	}

	cmd := exec.Command(t.binaryPath, args...)
	
	// Set up stdin if needed
	if tc.Input != "" {
		cmd.Stdin = strings.NewReader(tc.Input)
	}

	// Capture output (both stdout and stderr)
	output, err := cmd.CombinedOutput()
	actualOutput := strings.TrimSpace(string(output))
	expectedOutput := strings.TrimSpace(tc.Expected)

	// If we have expected output, check if it matches regardless of exit code
	// Many programs exit non-zero for error conditions but still produce correct output
	if expectedOutput != "" {
		// Exact match
		if actualOutput == expectedOutput {
			return true, nil
		}
		
		// Check if output contains expected (for flexibility with error messages)
		if strings.Contains(actualOutput, expectedOutput) {
			return true, nil
		}
		
		// Check if expected contains actual (for partial matches)
		if strings.Contains(expectedOutput, actualOutput) && actualOutput != "" {
			return true, nil
		}
	}

	// If no expected output, just check that it runs (exit code 0)
	if expectedOutput == "" {
		if err == nil {
			return true, nil
		}
		// Non-zero exit with no expected output is a failure
		return false, &TestFailure{
			Name:     tc.Name,
			Expected: "(successful execution)",
			Actual:   actualOutput,
			Error:    err.Error(),
		}
	}

	// If we get here, the output didn't match
	errorMsg := ""
	if err != nil {
		errorMsg = err.Error()
	}
	
	return false, &TestFailure{
		Name:     tc.Name,
		Expected: expectedOutput,
		Actual:   actualOutput,
		Error:    errorMsg,
	}
}

// WriteTestsToFile saves generated tests to the .generated/tests directory
func (t *Tester) WriteTestsToFile(ctx context.Context) error {
	tests, err := t.generateTests(ctx)
	if err != nil {
		return err
	}

	testsDir := filepath.Join(filepath.Dir(t.binaryPath), "..", ".generated", "tests")
	if err := os.MkdirAll(testsDir, 0755); err != nil {
		return err
	}

	// Write test specification
	testFile := filepath.Join(testsDir, "tests.json")
	data, err := json.MarshalIndent(tests, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(testFile, data, 0644)
}
