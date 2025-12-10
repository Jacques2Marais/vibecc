package generator

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/vibecc/vibecc/internal/llm"
	"github.com/vibecc/vibecc/internal/vibe"
)

// Generator handles C code generation from .vibe specifications
type Generator struct {
	provider llm.Provider
	project  *vibe.Project
	verbose  bool
}

// Result holds the generated code files
type Result struct {
	Files map[string]string // filename -> content
}

// New creates a new Generator
func New(provider llm.Provider, project *vibe.Project, verbose bool) *Generator {
	return &Generator{
		provider: provider,
		project:  project,
		verbose:  verbose,
	}
}

// Generate creates C code from .vibe specifications (full generation)
func (g *Generator) Generate(ctx context.Context) (*Result, error) {
	systemPrompt := `You are an expert C programmer for Vibe-Oriented Programming (VOP).
Your task is to generate clean, efficient, and safe C code based on the user's specifications.

Guidelines:
1. Generate complete, compilable C code
2. Use modern C practices (C11 or later)
3. Include proper error handling
4. Use meaningful variable and function names
5. Add brief comments for complex logic
6. Ensure memory safety (no leaks, buffer overflows)
7. Create a main.c as the entry point
8. Split code into logical files if the program is complex

Respond ONLY with valid JSON in this exact format:
{
  "files": {
    "main.c": "// Complete C code here",
    "utils.h": "// Header file if needed",
    "utils.c": "// Implementation if needed"
  }
}

Do not include any explanation outside the JSON.`

	userMessage := fmt.Sprintf("Generate C code for the following specifications:\n\n%s", g.project.CombinedContent())

	resp, err := g.provider.ChatWithSystem(ctx, systemPrompt, userMessage)
	if err != nil {
		return nil, fmt.Errorf("LLM request failed: %w", err)
	}

	return g.parseResponse(resp.Content)
}

// GenerateIncremental creates C code based on diff from previous version
func (g *Generator) GenerateIncremental(ctx context.Context, diff *vibe.Diff) (*Result, error) {
	// Load existing generated code
	existingCode, err := g.loadExistingCode()
	if err != nil {
		// Fall back to full generation if we can't load existing code
		return g.Generate(ctx)
	}

	systemPrompt := `You are an expert C programmer for Vibe-Oriented Programming (VOP).
The user has modified their .vibe specifications. Update the existing C code based on the changes.

Guidelines:
1. Only modify what's necessary based on the diff
2. Preserve existing code structure where possible
3. Ensure the code remains complete and compilable
4. Maintain memory safety

Respond ONLY with valid JSON containing ALL files (modified and unmodified):
{
  "files": {
    "main.c": "// Complete updated C code",
    "utils.h": "// Complete header (if exists)",
    "utils.c": "// Complete implementation (if exists)"
  }
}`

	var diffInfo strings.Builder
	diffInfo.WriteString("=== Changes to specifications ===\n")
	
	if len(diff.Added) > 0 {
		diffInfo.WriteString(fmt.Sprintf("New files: %v\n", diff.Added))
	}
	if len(diff.Removed) > 0 {
		diffInfo.WriteString(fmt.Sprintf("Removed files: %v\n", diff.Removed))
	}
	if len(diff.Modified) > 0 {
		diffInfo.WriteString("Modified files:\n")
		for file, change := range diff.Modified {
			diffInfo.WriteString(fmt.Sprintf("--- %s ---\n%s\n", file, change))
		}
	}

	diffInfo.WriteString("\n=== Current specifications ===\n")
	diffInfo.WriteString(g.project.CombinedContent())
	
	diffInfo.WriteString("\n\n=== Existing C code ===\n")
	for filename, content := range existingCode {
		diffInfo.WriteString(fmt.Sprintf("// === %s ===\n%s\n\n", filename, content))
	}

	resp, err := g.provider.ChatWithSystem(ctx, systemPrompt, diffInfo.String())
	if err != nil {
		return nil, fmt.Errorf("LLM request failed: %w", err)
	}

	return g.parseResponse(resp.Content)
}

func (g *Generator) parseResponse(content string) (*Result, error) {
	// Clean up response - remove markdown code blocks if present
	content = strings.TrimSpace(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	// Find JSON object boundaries
	startIdx := strings.Index(content, "{")
	endIdx := strings.LastIndex(content, "}")
	if startIdx == -1 || endIdx == -1 || endIdx <= startIdx {
		return nil, fmt.Errorf("invalid response format: no JSON found")
	}
	content = content[startIdx : endIdx+1]

	var result struct {
		Files map[string]string `json:"files"`
	}

	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w\nContent: %s", err, content[:min(500, len(content))])
	}

	if len(result.Files) == 0 {
		return nil, fmt.Errorf("no files generated")
	}

	return &Result{Files: result.Files}, nil
}

func (g *Generator) loadExistingCode() (map[string]string, error) {
	state, err := vibe.LoadState(g.project.RootPath)
	if err != nil {
		return nil, err
	}

	if len(state.GeneratedFiles) == 0 {
		return nil, fmt.Errorf("no existing generated files")
	}

	files := make(map[string]string)
	generatedDir := g.project.RootPath + "/.generated"
	
	for _, filename := range state.GeneratedFiles {
		content, err := readFile(generatedDir + "/" + filename)
		if err != nil {
			continue
		}
		files[filename] = content
	}

	if len(files) == 0 {
		return nil, fmt.Errorf("could not load any existing files")
	}

	return files, nil
}

func readFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
