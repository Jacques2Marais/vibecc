package vibe

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// File represents a .vibe specification file
type File struct {
	Path     string
	Name     string
	Content  string
	Checksum string
}

// Project represents a VOP project with all its .vibe files
type Project struct {
	RootPath string
	Files    []*File
}

// Discover finds all .vibe files in the given path
func Discover(path string) (*Project, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("path not found: %w", err)
	}

	project := &Project{
		RootPath: path,
		Files:    make([]*File, 0),
	}

	if !info.IsDir() {
		// Single file
		if !strings.HasSuffix(path, ".vibe") {
			return nil, fmt.Errorf("file must have .vibe extension: %s", path)
		}
		file, err := loadFile(path)
		if err != nil {
			return nil, err
		}
		project.Files = append(project.Files, file)
		project.RootPath = filepath.Dir(path)
		return project, nil
	}

	// Directory - find all .vibe files
	err = filepath.Walk(path, func(filePath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip hidden directories (like .vibe, .git, .generated)
		if info.IsDir() && strings.HasPrefix(info.Name(), ".") {
			return filepath.SkipDir
		}

		// Only process .vibe files
		if !info.IsDir() && strings.HasSuffix(info.Name(), ".vibe") {
			file, err := loadFile(filePath)
			if err != nil {
				return err
			}
			project.Files = append(project.Files, file)
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to scan directory: %w", err)
	}

	if len(project.Files) == 0 {
		return nil, fmt.Errorf("no .vibe files found in %s", path)
	}

	return project, nil
}

// loadFile reads a .vibe file and computes its checksum
func loadFile(path string) (*File, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}

	hash := sha256.Sum256(content)
	checksum := hex.EncodeToString(hash[:])

	return &File{
		Path:     path,
		Name:     filepath.Base(path),
		Content:  string(content),
		Checksum: checksum,
	}, nil
}

// CombinedContent returns all .vibe file contents combined
func (p *Project) CombinedContent() string {
	var builder strings.Builder
	for i, file := range p.Files {
		if i > 0 {
			builder.WriteString("\n\n---\n\n")
		}
		builder.WriteString(fmt.Sprintf("# File: %s\n\n", file.Name))
		builder.WriteString(file.Content)
	}
	return builder.String()
}

// GetChecksums returns a map of file paths to checksums
func (p *Project) GetChecksums() map[string]string {
	checksums := make(map[string]string)
	for _, file := range p.Files {
		// Use relative path from project root
		relPath, err := filepath.Rel(p.RootPath, file.Path)
		if err != nil {
			relPath = file.Path
		}
		checksums[relPath] = file.Checksum
	}
	return checksums
}
