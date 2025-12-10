package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/vibecc/vibecc/internal/compiler"
	"github.com/vibecc/vibecc/internal/config"
)

var (
	cfgFile   string
	noInspect bool
	output    string
	clean     bool
	provider  string
	model     string
	verbose   bool
)

var rootCmd = &cobra.Command{
	Use:   "vibecc [flags] <path>",
	Short: "Vibe-Oriented Programming Compiler",
	Long: `vibecc compiles .vibe specification files into efficient, safe C code
using an LLM, then builds standalone binaries.

Examples:
  vibecc .                    # Compile all .vibe files in current directory
  vibecc myapp.vibe           # Compile a single .vibe file
  vibecc --no-inspect .       # Skip code inspection before testing
  vibecc --clean .            # Clean and rebuild from scratch`,
	Args: cobra.MaximumNArgs(1),
	RunE: runCompile,
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize a new VOP project",
	Long:  `Creates the .vibe/ directory structure for tracking compilation state.`,
	RunE:  runInit,
}

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage vibecc configuration",
	Long:  `View or modify vibecc configuration settings.`,
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show current configuration",
	RunE:  runConfigShow,
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set a configuration value",
	Args:  cobra.ExactArgs(2),
	RunE:  runConfigSet,
}

func init() {
	cobra.OnInitialize(initConfig)

	// Global flags
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is .vibe/config.json)")
	rootCmd.PersistentFlags().StringVar(&provider, "provider", "", "LLM provider (openai, anthropic, gemini, cerebras, ollama)")
	rootCmd.PersistentFlags().StringVar(&model, "model", "", "LLM model to use")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")

	// Compile flags
	rootCmd.Flags().BoolVar(&noInspect, "no-inspect", false, "skip code inspection before testing")
	rootCmd.Flags().StringVarP(&output, "output", "o", "", "output binary path")
	rootCmd.Flags().BoolVar(&clean, "clean", false, "remove .generated/ and rebuild from scratch")

	// Bind flags to viper
	viper.BindPFlag("llm.provider", rootCmd.PersistentFlags().Lookup("provider"))
	viper.BindPFlag("llm.model", rootCmd.PersistentFlags().Lookup("model"))

	// Add subcommands
	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configSetCmd)
	rootCmd.AddCommand(initCmd)
	rootCmd.AddCommand(configCmd)
}

func initConfig() {
	config.Load(cfgFile)
}

func Execute() error {
	return rootCmd.Execute()
}

func runCompile(cmd *cobra.Command, args []string) error {
	// Determine target path
	targetPath := "."
	if len(args) > 0 {
		targetPath = args[0]
	}

	absPath, err := filepath.Abs(targetPath)
	if err != nil {
		return fmt.Errorf("invalid path: %w", err)
	}

	// Get configuration
	cfg := config.Get()

	// Create compiler options
	opts := compiler.Options{
		Path:      absPath,
		NoInspect: noInspect,
		Output:    output,
		Clean:     clean,
		Verbose:   verbose,
		Provider:  cfg.LLM.Provider,
		Model:     cfg.LLM.Model,
	}

	// Run compilation
	c := compiler.New(opts)
	return c.Run()
}

func runInit(cmd *cobra.Command, args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	vibeDir := filepath.Join(cwd, ".vibe")
	
	// Check if already initialized
	if _, err := os.Stat(vibeDir); err == nil {
		fmt.Println("VOP project already initialized.")
		return nil
	}

	// Create directory structure
	dirs := []string{
		vibeDir,
		filepath.Join(vibeDir, "history"),
		filepath.Join(vibeDir, "diffs"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create %s: %w", dir, err)
		}
	}

	// Create default state.json
	stateFile := filepath.Join(vibeDir, "state.json")
	if err := os.WriteFile(stateFile, []byte("{}"), 0644); err != nil {
		return fmt.Errorf("failed to create state.json: %w", err)
	}

	// Create default config.json
	configFile := filepath.Join(vibeDir, "config.json")
	defaultConfig := `{
  "llm": {
    "provider": "openai",
    "model": "gpt-4",
    "base_url": null
  }
}
`
	if err := os.WriteFile(configFile, []byte(defaultConfig), 0644); err != nil {
		return fmt.Errorf("failed to create config.json: %w", err)
	}

	fmt.Println("Initialized VOP project in", vibeDir)
	fmt.Println("\nCreated:")
	fmt.Println("  .vibe/config.json  - Project configuration")
	fmt.Println("  .vibe/state.json   - Compilation state tracking")
	fmt.Println("  .vibe/history/     - .vibe file snapshots")
	fmt.Println("  .vibe/diffs/       - Incremental diffs")
	fmt.Println("\nNext steps:")
	fmt.Println("  1. Set your API key: export VIBECC_API_KEY=your-key")
	fmt.Println("  2. Create a .vibe file with your specifications")
	fmt.Println("  3. Run: vibecc .")

	return nil
}

func runConfigShow(cmd *cobra.Command, args []string) error {
	cfg := config.Get()
	fmt.Printf("LLM Provider: %s\n", cfg.LLM.Provider)
	fmt.Printf("LLM Model:    %s\n", cfg.LLM.Model)
	if cfg.LLM.BaseURL != "" {
		fmt.Printf("Base URL:     %s\n", cfg.LLM.BaseURL)
	}
	return nil
}

func runConfigSet(cmd *cobra.Command, args []string) error {
	key := args[0]
	value := args[1]

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	configPath := filepath.Join(cwd, ".vibe", "config.json")
	return config.Set(configPath, key, value)
}
