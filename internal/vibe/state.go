package vibe

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// State represents the compilation state stored in .vibe/state.json
type State struct {
	Checksums     map[string]string `json:"checksums"`
	LastCompiled  string            `json:"last_compiled,omitempty"`
	GeneratedFiles []string         `json:"generated_files,omitempty"`
}

// LoadState loads the state from .vibe/state.json
func LoadState(projectPath string) (*State, error) {
	statePath := filepath.Join(projectPath, ".vibe", "state.json")
	
	data, err := os.ReadFile(statePath)
	if err != nil {
		if os.IsNotExist(err) {
			return &State{
				Checksums: make(map[string]string),
			}, nil
		}
		return nil, fmt.Errorf("failed to read state: %w", err)
	}

	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("failed to parse state: %w", err)
	}

	if state.Checksums == nil {
		state.Checksums = make(map[string]string)
	}

	return &state, nil
}

// Save writes the state to .vibe/state.json
func (s *State) Save(projectPath string) error {
	statePath := filepath.Join(projectPath, ".vibe", "state.json")
	
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize state: %w", err)
	}

	if err := os.WriteFile(statePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write state: %w", err)
	}

	return nil
}

// Diff represents changes between old and new .vibe files
type Diff struct {
	Added    []string          // New files
	Removed  []string          // Deleted files
	Modified map[string]string // File -> diff text
}

// HasChanges returns true if there are any changes
func (d *Diff) HasChanges() bool {
	return len(d.Added) > 0 || len(d.Removed) > 0 || len(d.Modified) > 0
}

// ComputeDiff compares current project state with previous state
func ComputeDiff(project *Project, previousState *State) (*Diff, error) {
	diff := &Diff{
		Added:    make([]string, 0),
		Removed:  make([]string, 0),
		Modified: make(map[string]string),
	}

	currentChecksums := project.GetChecksums()

	// Find added and modified files
	for path, checksum := range currentChecksums {
		prevChecksum, exists := previousState.Checksums[path]
		if !exists {
			diff.Added = append(diff.Added, path)
		} else if prevChecksum != checksum {
			// File was modified - compute actual diff
			oldContent, err := loadPreviousContent(project.RootPath, path)
			if err != nil {
				// If we can't load old content, treat as new
				diff.Added = append(diff.Added, path)
				continue
			}
			
			// Find current file
			var newContent string
			for _, f := range project.Files {
				relPath, _ := filepath.Rel(project.RootPath, f.Path)
				if relPath == path {
					newContent = f.Content
					break
				}
			}

			dmp := diffmatchpatch.New()
			diffs := dmp.DiffMain(oldContent, newContent, false)
			diff.Modified[path] = dmp.DiffPrettyText(diffs)
		}
	}

	// Find removed files
	for path := range previousState.Checksums {
		if _, exists := currentChecksums[path]; !exists {
			diff.Removed = append(diff.Removed, path)
		}
	}

	return diff, nil
}

// loadPreviousContent loads a file's previous content from history
func loadPreviousContent(projectPath string, relPath string) (string, error) {
	historyPath := filepath.Join(projectPath, ".vibe", "history", relPath)
	data, err := os.ReadFile(historyPath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// SaveHistory saves current .vibe files to history for future diffs
func SaveHistory(project *Project) error {
	historyDir := filepath.Join(project.RootPath, ".vibe", "history")
	
	for _, file := range project.Files {
		relPath, err := filepath.Rel(project.RootPath, file.Path)
		if err != nil {
			relPath = file.Name
		}
		
		historyPath := filepath.Join(historyDir, relPath)
		
		// Create directory structure if needed
		if err := os.MkdirAll(filepath.Dir(historyPath), 0755); err != nil {
			return fmt.Errorf("failed to create history dir: %w", err)
		}
		
		if err := os.WriteFile(historyPath, []byte(file.Content), 0644); err != nil {
			return fmt.Errorf("failed to save history for %s: %w", relPath, err)
		}
	}
	
	return nil
}

// Summary returns a human-readable summary of the diff
func (d *Diff) Summary() string {
	if !d.HasChanges() {
		return "No changes detected in .vibe files"
	}

	var summary string
	if len(d.Added) > 0 {
		summary += fmt.Sprintf("Added: %v\n", d.Added)
	}
	if len(d.Removed) > 0 {
		summary += fmt.Sprintf("Removed: %v\n", d.Removed)
	}
	if len(d.Modified) > 0 {
		files := make([]string, 0, len(d.Modified))
		for f := range d.Modified {
			files = append(files, f)
		}
		summary += fmt.Sprintf("Modified: %v\n", files)
	}
	return summary
}
