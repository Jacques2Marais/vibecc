package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

// Config represents the vibecc configuration
type Config struct {
	LLM LLMConfig `json:"llm" mapstructure:"llm"`
}

// LLMConfig represents LLM-specific configuration
type LLMConfig struct {
	Provider string `json:"provider" mapstructure:"provider"`
	Model    string `json:"model" mapstructure:"model"`
	BaseURL  string `json:"base_url" mapstructure:"base_url"`
}

var currentConfig *Config

// Load initializes the configuration with the layered approach:
// 1. Built-in defaults
// 2. Global config (~/.vibecc/config.json)
// 3. Project config (.vibe/config.json)
// 4. Environment variables
// 5. CLI flags (handled by viper binding)
func Load(cfgFile string) {
	// Set defaults
	viper.SetDefault("llm.provider", "openai")
	viper.SetDefault("llm.model", "gpt-4")
	viper.SetDefault("llm.base_url", "")

	// Configure viper
	viper.SetConfigType("json")

	// Load global config first (~/.vibecc/config.json)
	homeDir, err := os.UserHomeDir()
	if err == nil {
		globalConfigPath := filepath.Join(homeDir, ".vibecc", "config.json")
		if _, err := os.Stat(globalConfigPath); err == nil {
			viper.SetConfigFile(globalConfigPath)
			viper.MergeInConfig()
		}
	}

	// Load project config (.vibe/config.json) - overrides global
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		cwd, err := os.Getwd()
		if err == nil {
			projectConfigPath := filepath.Join(cwd, ".vibe", "config.json")
			if _, err := os.Stat(projectConfigPath); err == nil {
				viper.SetConfigFile(projectConfigPath)
			}
		}
	}
	viper.MergeInConfig()

	// Environment variables override config files
	viper.SetEnvPrefix("VIBECC")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	// Bind specific environment variables
	viper.BindEnv("llm.provider", "VIBECC_PROVIDER")
	viper.BindEnv("llm.model", "VIBECC_MODEL")
	viper.BindEnv("llm.base_url", "VIBECC_BASE_URL")

	// Unmarshal into config struct
	currentConfig = &Config{}
	viper.Unmarshal(currentConfig)
}

// Get returns the current configuration
func Get() *Config {
	if currentConfig == nil {
		Load("")
	}
	return currentConfig
}

// GetAPIKey returns the API key from environment variables
// API keys should never be stored in config files
func GetAPIKey() string {
	// Check provider-specific keys first
	provider := strings.ToLower(Get().LLM.Provider)
	
	switch provider {
	case "openai":
		if key := os.Getenv("OPENAI_API_KEY"); key != "" {
			return key
		}
	case "anthropic":
		if key := os.Getenv("ANTHROPIC_API_KEY"); key != "" {
			return key
		}
	case "gemini", "google":
		if key := os.Getenv("GEMINI_API_KEY"); key != "" {
			return key
		}
		if key := os.Getenv("GOOGLE_API_KEY"); key != "" {
			return key
		}
	case "cerebras":
		if key := os.Getenv("CEREBRAS_API_KEY"); key != "" {
			return key
		}
	}
	
	// Fall back to generic VIBECC_API_KEY
	return os.Getenv("VIBECC_API_KEY")
}

// Set updates a configuration value in the specified config file
func Set(configPath string, key string, value string) error {
	// Read existing config
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			data = []byte("{}")
		} else {
			return fmt.Errorf("failed to read config: %w", err)
		}
	}

	// Parse JSON
	var cfg map[string]interface{}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("failed to parse config: %w", err)
	}

	// Set nested value
	parts := strings.Split(key, ".")
	current := cfg
	for i, part := range parts {
		if i == len(parts)-1 {
			current[part] = value
		} else {
			if _, ok := current[part]; !ok {
				current[part] = make(map[string]interface{})
			}
			current = current[part].(map[string]interface{})
		}
	}

	// Write back
	output, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize config: %w", err)
	}

	if err := os.WriteFile(configPath, output, 0644); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	fmt.Printf("Set %s = %s\n", key, value)
	return nil
}
