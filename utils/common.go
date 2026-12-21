package utils

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vinisman/bbctl/internal/config"
	"gopkg.in/yaml.v3"
)

func SafeValue[T any](v *T) T {
	var zero T
	if v == nil {
		return zero
	}
	return *v
}

func SafeInterface(v interface{}) string {
	if v == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%v", v)
}

func Int32PtrToString(v *int32) string {
	if v == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%d", *v)
}

func Int64PtrToString(v *int64) string {
	if v == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%d", *v)
}

func ParseColumnsToLower(columns string) []string {
	if columns == "" {
		return nil
	}
	parts := strings.Split(columns, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, strings.ToLower(s))
		}
	}
	return out
}

// ParseColumns splits a comma-separated string and trims whitespace from each
// element without changing case. Use this for Bitbucket identifiers (project
// keys, repository slugs) where the original casing must be preserved.
func ParseColumns(columns string) []string {
	if columns == "" {
		return nil
	}
	parts := strings.Split(columns, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func isSafePath(path string) bool {
	cleanPath := filepath.Clean(path)
	// Allow relative and absolute paths.
	// We only reject empty paths or ones containing NUL.
	decision := cleanPath != "" && !strings.ContainsRune(cleanPath, '\x00')
	config.GlobalLogger.Debug("isSafePath check",
		"original_path", path,
		"cleaned_path", cleanPath,
		"result", decision,
	)
	return decision
}

func normalizePath(path string) string {
	if strings.HasPrefix(path, "/tmp/") {
		tempDir := os.TempDir()
		rest := strings.TrimPrefix(path, "/tmp")
		return filepath.Join(tempDir, rest)
	}
	return path
}

// Warnf prints a warning to stderr without aborting the command.
func Warnf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "warning: "+format+"\n", args...)
}

func readInput(filePath string) ([]byte, error) {
	if filePath == "-" {
		// Read from stdin (cross-platform)
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("failed to read from stdin: %w", err)
		}
		return data, nil
	}

	// Normalize the file path
	filePath = normalizePath(filePath)

	// Validate the file path
	if !isSafePath(filePath) {
		return nil, fmt.Errorf("invalid file path")
	}

	cleanPath := filepath.Clean(filePath)
	data, err := os.ReadFile(cleanPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", filePath, err)
	}
	return data, nil
}

// ParseFile is a universal function that parses YAML or JSON files into the provided struct pointer
func ParseFile[T any](filePath string, out *T) error {
	data, err := readInput(filePath)
	if err != nil {
		return err
	}

	// Parse the data based on extension
	return parseData(filePath, data, out)
}

// ParseFileWarnUnknown parses the file like ParseFile but additionally emits a
// warning to stderr if unknown or duplicate mapping keys are present. Parsing
// stays backward compatible: malformed-extra-field files are still accepted.
func ParseFileWarnUnknown[T any](filePath string, out *T) error {
	data, err := readInput(filePath)
	if err != nil {
		return err
	}
	if err := parseData(filePath, data, out); err != nil {
		return err
	}

	var strict T
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".json":
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&strict); err != nil && !errors.Is(err, io.EOF) {
			Warnf("%s: unknown or duplicate field may be ignored: %v", filePath, err)
		}
	default:
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(&strict); err != nil && !errors.Is(err, io.EOF) {
			Warnf("%s: unknown or duplicate field may be ignored: %v", filePath, err)
		}
	}
	return nil
}

// parseData parses the byte slice into the struct based on file extension
func parseData[T any](filePath string, data []byte, out *T) error {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".yaml", ".yml":
		// Parse YAML
		if err := yaml.Unmarshal(data, out); err != nil {
			return fmt.Errorf("failed to parse YAML file %s: %w", filePath, err)
		}
	case ".json":
		// Parse JSON
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("failed to parse JSON file %s: %w", filePath, err)
		}
	default:
		// Fallback: try YAML
		if err := yaml.Unmarshal(data, out); err != nil {
			return fmt.Errorf("unknown format or failed to parse YAML/JSON file %s: %w", filePath, err)
		}
	}
	return nil
}

// Helpers
func OptionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func OptionalBool(b bool) *bool {
	return &b
}
