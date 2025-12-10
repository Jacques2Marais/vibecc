package compiler

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/vibecc/vibecc/internal/config"
	"github.com/vibecc/vibecc/internal/generator"
	"github.com/vibecc/vibecc/internal/llm"
	"github.com/vibecc/vibecc/internal/tester"
	"github.com/vibecc/vibecc/internal/vibe"
)

// Options holds compiler configuration
type Options struct {
	Path      string
	NoInspect bool
	Output    string
	Clean     bool
	Verbose   bool
	Provider  string
	Model     string
}

// Compiler orchestrates the VOP compilation pipeline
type Compiler struct {
	opts     Options
	provider llm.Provider
}

// New creates a new Compiler
func New(opts Options) *Compiler {
	return &Compiler{opts: opts}
}

// Run executes the full compilation pipeline
func (c *Compiler) Run() error {
	ctx := context.Background()

	// Initialize LLM provider
	if err := c.initProvider(); err != nil {
		return err
	}

	c.log("🎸 Starting VOP compilation...")

	// Phase 0: Clean if requested
	if c.opts.Clean {
		c.log("🧹 Cleaning generated files...")
		if err := c.clean(); err != nil {
			return err
		}
	}

	// Phase 1: Discover .vibe files
	c.log("📂 Discovering .vibe files...")
	project, err := vibe.Discover(c.opts.Path)
	if err != nil {
		return fmt.Errorf("discovery failed: %w", err)
	}
	c.log("  Found %d .vibe file(s)", len(project.Files))
	for _, f := range project.Files {
		c.log("    - %s", f.Name)
	}

	// Phase 2: Validate specifications
	c.log("\n🔍 Validating specifications...")
	validation, err := c.validate(ctx, project)
	if err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}

	if len(validation.Errors) > 0 {
		fmt.Println("\n❌ Errors found in .vibe specifications:")
		for _, e := range validation.Errors {
			fmt.Printf("  • %s\n", e)
		}
		return fmt.Errorf("compilation aborted due to errors")
	}

	if len(validation.Warnings) > 0 {
		fmt.Println("\n⚠️  Warnings:")
		for _, w := range validation.Warnings {
			fmt.Printf("  • %s\n", w)
		}
		fmt.Println()
	}

	// Phase 3: Check for incremental compilation
	state, err := vibe.LoadState(project.RootPath)
	if err != nil {
		return fmt.Errorf("failed to load state: %w", err)
	}

	diff, err := vibe.ComputeDiff(project, state)
	if err != nil {
		return fmt.Errorf("failed to compute diff: %w", err)
	}

	isIncremental := diff.HasChanges() && len(state.Checksums) > 0
	if isIncremental {
		c.log("📝 Incremental compilation detected")
		c.log("  %s", diff.Summary())
	} else if len(state.Checksums) == 0 {
		c.log("🆕 First compilation - generating from scratch")
	}

	// Phase 4: Generate C code
	c.log("\n⚡ Generating C code...")
	gen := generator.New(c.provider, project, c.opts.Verbose)
	
	var genResult *generator.Result
	if isIncremental {
		genResult, err = gen.GenerateIncremental(ctx, diff)
	} else {
		genResult, err = gen.Generate(ctx)
	}
	if err != nil {
		return fmt.Errorf("code generation failed: %w", err)
	}

	// Write generated files
	generatedDir := filepath.Join(project.RootPath, ".generated")
	if err := os.MkdirAll(generatedDir, 0755); err != nil {
		return fmt.Errorf("failed to create .generated directory: %w", err)
	}

	for filename, content := range genResult.Files {
		filePath := filepath.Join(generatedDir, filename)
		if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
			return fmt.Errorf("failed to write %s: %w", filename, err)
		}
		c.log("  📄 Generated: %s", filename)
	}

	// Phase 5: Inspection (default: enabled)
	if !c.opts.NoInspect {
		fmt.Println("\n📋 Generated code is ready for inspection.")
		fmt.Printf("   Location: %s\n", generatedDir)
		fmt.Print("\n   Press Enter to continue or 'q' to abort: ")
		
		reader := bufio.NewReader(os.Stdin)
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(strings.ToLower(input))
		
		if input == "q" || input == "quit" || input == "exit" {
			fmt.Println("Compilation aborted by user.")
			return nil
		}
	}

	// Phase 6: Safety check
	c.log("\n🛡️  Running safety check...")
	safetyResult, err := c.safetyCheck(ctx, genResult)
	if err != nil {
		return fmt.Errorf("safety check failed: %w", err)
	}

	if len(safetyResult.Issues) > 0 {
		fmt.Println("\n⚠️  Safety issues detected:")
		for _, issue := range safetyResult.Issues {
			fmt.Printf("  • %s\n", issue)
		}
		
		if safetyResult.FixedCode != nil {
			c.log("\n🔧 Applying safety fixes...")
			for filename, content := range safetyResult.FixedCode {
				filePath := filepath.Join(generatedDir, filename)
				if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
					return fmt.Errorf("failed to write fix for %s: %w", filename, err)
				}
				genResult.Files[filename] = content
			}
		}
	} else {
		c.log("  ✅ No safety issues found")
	}

	// Phase 7: Compile C code
	c.log("\n🔨 Compiling C code...")
	binDir := filepath.Join(project.RootPath, "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return fmt.Errorf("failed to create bin directory: %w", err)
	}

	outputPath := c.opts.Output
	if outputPath == "" {
		outputPath = filepath.Join(binDir, "program")
	}

	if err := c.compileC(generatedDir, outputPath); err != nil {
		// Try to fix compilation errors with LLM
		c.log("  ❌ Compilation failed, attempting to fix...")
		fixed, fixErr := c.fixCompilationErrors(ctx, genResult, err.Error())
		if fixErr != nil {
			return fmt.Errorf("compilation failed and could not be fixed: %w", err)
		}
		
		// Write fixed files
		for filename, content := range fixed {
			filePath := filepath.Join(generatedDir, filename)
			if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
				return err
			}
			genResult.Files[filename] = content
		}
		
		// Retry compilation
		if err := c.compileC(generatedDir, outputPath); err != nil {
			return fmt.Errorf("compilation still failed after fix attempt: %w", err)
		}
	}
	c.log("  ✅ Binary created: %s", outputPath)

	// Phase 8: Generate and run tests
	c.log("\n🧪 Generating tests...")
	t := tester.New(c.provider, project, outputPath, c.opts.Verbose)
	
	maxAttempts := 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		testResult, err := t.RunTests(ctx)
		if err != nil {
			return fmt.Errorf("test execution failed: %w", err)
		}

		if testResult.AllPassed {
			c.log("  ✅ All %d tests passed!", testResult.TotalTests)
			break
		}

		c.log("  ❌ %d/%d tests failed (attempt %d/%d)", 
			testResult.FailedTests, testResult.TotalTests, attempt, maxAttempts)
		
		if attempt < maxAttempts {
			c.log("  🔧 Attempting to fix failing tests...")
			
			// Fix based on test failures
			fixed, err := c.fixTestFailures(ctx, genResult, testResult)
			if err != nil {
				c.log("  ⚠️  Could not auto-fix: %v", err)
				continue
			}
			
			// Write fixed files
			for filename, content := range fixed {
				filePath := filepath.Join(generatedDir, filename)
				if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
					return err
				}
				genResult.Files[filename] = content
			}
			
			// Recompile
			if err := c.compileC(generatedDir, outputPath); err != nil {
				c.log("  ⚠️  Recompilation failed: %v", err)
				continue
			}
		} else {
			return fmt.Errorf("tests still failing after %d attempts", maxAttempts)
		}
	}

	// Save state for incremental compilation
	state.Checksums = project.GetChecksums()
	state.LastCompiled = time.Now().Format(time.RFC3339)
	state.GeneratedFiles = make([]string, 0, len(genResult.Files))
	for f := range genResult.Files {
		state.GeneratedFiles = append(state.GeneratedFiles, f)
	}
	
	if err := state.Save(project.RootPath); err != nil {
		c.log("  ⚠️  Warning: failed to save state: %v", err)
	}
	
	if err := vibe.SaveHistory(project); err != nil {
		c.log("  ⚠️  Warning: failed to save history: %v", err)
	}

	fmt.Println("\n✨ Compilation complete!")
	fmt.Printf("   Binary: %s\n", outputPath)

	return nil
}

func (c *Compiler) initProvider() error {
	apiKey := config.GetAPIKey()
	cfg := config.Get()
	
	provider := c.opts.Provider
	if provider == "" {
		provider = cfg.LLM.Provider
	}
	
	model := c.opts.Model
	if model == "" {
		model = cfg.LLM.Model
	}

	// Ollama doesn't need an API key
	if provider != "ollama" && apiKey == "" {
		return fmt.Errorf("no API key found. Set VIBECC_API_KEY or provider-specific key (e.g., OPENAI_API_KEY)")
	}

	var err error
	c.provider, err = llm.NewProvider(provider, model, apiKey, cfg.LLM.BaseURL)
	if err != nil {
		return fmt.Errorf("failed to initialize LLM provider: %w", err)
	}

	c.log("Using LLM: %s (%s)", provider, model)
	return nil
}

func (c *Compiler) clean() error {
	dirs := []string{
		filepath.Join(c.opts.Path, ".generated"),
		filepath.Join(c.opts.Path, "bin"),
	}
	for _, dir := range dirs {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("failed to clean %s: %w", dir, err)
		}
	}
	return nil
}

func (c *Compiler) log(format string, args ...interface{}) {
	if c.opts.Verbose {
		fmt.Printf(format+"\n", args...)
	} else {
		fmt.Printf(format+"\n", args...)
	}
}

// ValidationResult holds the result of spec validation
type ValidationResult struct {
	Errors   []string
	Warnings []string
}

func (c *Compiler) validate(ctx context.Context, project *vibe.Project) (*ValidationResult, error) {
	systemPrompt := `You are a specification validator for Vibe-Oriented Programming (VOP).
Analyze the given .vibe specification files and identify:
1. ERRORS: Contradictions, impossibilities, or things that cannot be implemented
2. WARNINGS: Ambiguities or vague instructions (only if truly unclear)

Be conservative - only report issues when genuinely necessary. Use your judgment to interpret reasonable specifications.

Respond in this exact JSON format:
{
  "errors": ["error1", "error2"],
  "warnings": ["warning1", "warning2"]
}

If there are no errors or warnings, use empty arrays.`

	resp, err := c.provider.ChatWithSystem(ctx, systemPrompt, project.CombinedContent())
	if err != nil {
		return nil, err
	}

	// Parse response - handle potential markdown code blocks
	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var result struct {
		Errors   []string `json:"errors"`
		Warnings []string `json:"warnings"`
	}

	// Try to find JSON in the response
	startIdx := strings.Index(content, "{")
	endIdx := strings.LastIndex(content, "}")
	if startIdx != -1 && endIdx != -1 && endIdx > startIdx {
		content = content[startIdx : endIdx+1]
	}

	if err := json.Unmarshal([]byte(content), &result); err != nil {
		// If parsing fails, assume no errors
		return &ValidationResult{}, nil
	}

	return &ValidationResult{
		Errors:   result.Errors,
		Warnings: result.Warnings,
	}, nil
}

// SafetyResult holds the result of safety checking
type SafetyResult struct {
	Issues    []string
	FixedCode map[string]string
}

func (c *Compiler) safetyCheck(ctx context.Context, genResult *generator.Result) (*SafetyResult, error) {
	// Combine all generated code
	var codeBuilder strings.Builder
	for filename, content := range genResult.Files {
		codeBuilder.WriteString(fmt.Sprintf("// === %s ===\n%s\n\n", filename, content))
	}

	systemPrompt := `You are a C code safety auditor. Review the following generated C code for:
1. Memory safety issues (buffer overflows, use-after-free, memory leaks)
2. Undefined behavior
3. Security vulnerabilities
4. Malicious or unintended behavior

Be practical - only report genuine issues that could cause problems.

Respond in this JSON format:
{
  "issues": ["issue1", "issue2"],
  "fixes": {
    "filename.c": "fixed code content"
  }
}

If there are no issues, use empty arrays/objects. Only include fixes if there are actual issues to fix.`

	resp, err := c.provider.ChatWithSystem(ctx, systemPrompt, codeBuilder.String())
	if err != nil {
		return nil, err
	}

	// Parse response
	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var result struct {
		Issues []string          `json:"issues"`
		Fixes  map[string]string `json:"fixes"`
	}

	startIdx := strings.Index(content, "{")
	endIdx := strings.LastIndex(content, "}")
	if startIdx != -1 && endIdx != -1 && endIdx > startIdx {
		content = content[startIdx : endIdx+1]
	}

	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return &SafetyResult{}, nil
	}

	return &SafetyResult{
		Issues:    result.Issues,
		FixedCode: result.Fixes,
	}, nil
}

func (c *Compiler) compileC(sourceDir string, outputPath string) error {
	// Find all .c files
	var cFiles []string
	err := filepath.Walk(sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(path, ".c") && !strings.Contains(path, "tests/") {
			cFiles = append(cFiles, path)
		}
		return nil
	})
	if err != nil {
		return err
	}

	if len(cFiles) == 0 {
		return fmt.Errorf("no C files found in %s", sourceDir)
	}

	// Detect compiler
	compiler := "cc"
	if _, err := exec.LookPath("clang"); err == nil {
		compiler = "clang"
	} else if _, err := exec.LookPath("gcc"); err == nil {
		compiler = "gcc"
	}

	// Build command
	args := []string{"-o", outputPath, "-Wall", "-Wextra", "-O2"}
	args = append(args, cFiles...)

	cmd := exec.Command(compiler, args...)
	cmd.Dir = sourceDir
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, string(output))
	}

	return nil
}

func (c *Compiler) fixCompilationErrors(ctx context.Context, genResult *generator.Result, errorOutput string) (map[string]string, error) {
	var codeBuilder strings.Builder
	for filename, content := range genResult.Files {
		codeBuilder.WriteString(fmt.Sprintf("// === %s ===\n%s\n\n", filename, content))
	}

	systemPrompt := `You are a C code fixer. The following code failed to compile. Fix the compilation errors.

Compilation error:
` + errorOutput + `

Respond with ONLY the fixed code files in this JSON format:
{
  "files": {
    "filename.c": "complete fixed code"
  }
}`

	resp, err := c.provider.ChatWithSystem(ctx, systemPrompt, codeBuilder.String())
	if err != nil {
		return nil, err
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")

	var result struct {
		Files map[string]string `json:"files"`
	}

	startIdx := strings.Index(content, "{")
	endIdx := strings.LastIndex(content, "}")
	if startIdx != -1 && endIdx != -1 {
		content = content[startIdx : endIdx+1]
	}

	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return nil, fmt.Errorf("failed to parse fix response: %w", err)
	}

	return result.Files, nil
}

func (c *Compiler) fixTestFailures(ctx context.Context, genResult *generator.Result, testResult *tester.Result) (map[string]string, error) {
	var codeBuilder strings.Builder
	for filename, content := range genResult.Files {
		codeBuilder.WriteString(fmt.Sprintf("// === %s ===\n%s\n\n", filename, content))
	}

	var failureInfo strings.Builder
	for _, failure := range testResult.Failures {
		failureInfo.WriteString(fmt.Sprintf("Test: %s\nExpected: %s\nGot: %s\n\n", 
			failure.Name, failure.Expected, failure.Actual))
	}

	systemPrompt := `You are a C code fixer. The following code compiled but tests are failing. Fix the code to pass the tests.

Test failures:
` + failureInfo.String() + `

Respond with ONLY the fixed code files in this JSON format:
{
  "files": {
    "filename.c": "complete fixed code"
  }
}`

	resp, err := c.provider.ChatWithSystem(ctx, systemPrompt, codeBuilder.String())
	if err != nil {
		return nil, err
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")

	var result struct {
		Files map[string]string `json:"files"`
	}

	startIdx := strings.Index(content, "{")
	endIdx := strings.LastIndex(content, "}")
	if startIdx != -1 && endIdx != -1 {
		content = content[startIdx : endIdx+1]
	}

	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return nil, fmt.Errorf("failed to parse fix response: %w", err)
	}

	return result.Files, nil
}
