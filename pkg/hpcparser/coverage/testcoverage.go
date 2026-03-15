package coverage

import (
	"os"
	"path/filepath"
	"strings"
)

// ScanTestCoverage scans test files under rootDir and populates the Tested
// field on a copy of the provided DirectiveCoverage entries. A directive is
// considered tested only when BOTH conditions are met:
//  1. The directive string or any alias appears in a test file (case-insensitive)
//  2. The MapsTo field name (last segment) appears as an assertion pattern
//
// Entries with StatusUnsupported are skipped (they won't have tests).
func ScanTestCoverage(rootDir string, entries []DirectiveCoverage, scheduler string) []DirectiveCoverage {
	// Collect all test file contents
	contents := collectTestContents(rootDir)

	// Build result as a copy
	result := make([]DirectiveCoverage, len(entries))
	copy(result, entries)

	for i := range result {
		if result[i].Status == StatusUnsupported {
			continue
		}
		if result[i].MapsTo == "" {
			continue
		}

		dirFound := false
		fieldFound := false

		for _, content := range contents {
			if directiveInContent(result[i].Directive, result[i].Aliases, content) {
				dirFound = true
			}
			if fieldAssertedInContent(result[i].MapsTo, content) {
				fieldFound = true
			}
			if dirFound && fieldFound {
				break
			}
		}

		result[i].Tested = dirFound && fieldFound
	}

	return result
}

// collectTestContents walks rootDir and reads all test-relevant files.
// It looks for *_test.go files and testdata script files (.sh, .sub, .jcl).
func collectTestContents(rootDir string) []string {
	var contents []string

	_ = filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // skip unreadable paths
		}
		if info.IsDir() {
			return nil
		}

		name := info.Name()
		isTestGo := strings.HasSuffix(name, "_test.go")
		isTestData := false

		// Check if in testdata directory
		if strings.Contains(path, "testdata") {
			ext := strings.ToLower(filepath.Ext(name))
			if ext == ".sh" || ext == ".sub" || ext == ".jcl" {
				isTestData = true
			}
		}

		if isTestGo || isTestData {
			content, err := readFileContents(path)
			if err == nil && content != "" {
				contents = append(contents, content)
			}
		}

		return nil
	})

	return contents
}

// readFileContents reads the entire file at path and returns its content as a string.
func readFileContents(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// directiveInContent checks whether the directive string or any of its aliases
// appear in the content (case-insensitive).
func directiveInContent(directive string, aliases []string, content string) bool {
	lower := strings.ToLower(content)
	if strings.Contains(lower, strings.ToLower(directive)) {
		return true
	}
	for _, alias := range aliases {
		if strings.Contains(lower, strings.ToLower(alias)) {
			return true
		}
	}
	return false
}

// fieldAssertedInContent checks whether the last segment of a MapsTo path
// appears in assertion-like patterns within the content.
// It looks for patterns like ".FieldName", "FieldName:", and quoted "fieldname".
func fieldAssertedInContent(mapsTo string, content string) bool {
	parts := strings.Split(mapsTo, ".")
	if len(parts) == 0 {
		return false
	}
	fieldName := parts[len(parts)-1]
	if fieldName == "" {
		return false
	}

	lower := strings.ToLower(content)
	lowerField := strings.ToLower(fieldName)

	// Check for .FieldName (struct field access)
	if strings.Contains(lower, "."+lowerField) {
		return true
	}

	// Check for FieldName: (JSON/YAML key or map key)
	if strings.Contains(lower, lowerField+":") {
		return true
	}

	// Check for "fieldname" (quoted string in assertions)
	if strings.Contains(lower, "\""+lowerField+"\"") {
		return true
	}

	return false
}
