package constraint

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// ParseLSFResourceReq parses an LSF -R resource requirement string into a
// structured ResourceRequirement. LSF -R strings contain sections in the
// form "section[contents]", where known sections are select, order, rusage,
// span, and same.
//
// Example: "select[mem>4000] rusage[mem=4000:duration=1] span[hosts=1]"
func ParseLSFResourceReq(rValue string) (*ir.ResourceRequirement, error) {
	rValue = strings.TrimSpace(rValue)
	if rValue == "" {
		return nil, fmt.Errorf("empty resource requirement")
	}

	req := &ir.ResourceRequirement{
		Raw: rValue,
	}

	sections, err := extractSections(rValue)
	if err != nil {
		return nil, fmt.Errorf("parsing resource requirement: %w", err)
	}

	for _, sec := range sections {
		switch sec.name {
		case "select":
			req.Select = sec.contents
		case "order":
			req.Order = sec.contents
		case "rusage":
			entries, err := parseRusageContents(sec.contents)
			if err != nil {
				return req, fmt.Errorf("parsing rusage: %w", err)
			}
			req.Rusage = entries
		case "span":
			req.Span = sec.contents
		case "same":
			req.Same = sec.contents
		}
	}

	return req, nil
}

// section represents a parsed "name[contents]" pair from an LSF -R string.
type section struct {
	name     string
	contents string
}

// extractSections extracts all "name[contents]" pairs from an LSF -R string,
// using bracket matching to handle nested brackets correctly.
func extractSections(s string) ([]section, error) {
	var sections []section
	i := 0

	for i < len(s) {
		// Skip whitespace.
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			break
		}

		// Read section name (letters until '[').
		nameStart := i
		for i < len(s) && s[i] != '[' && s[i] != ' ' && s[i] != '\t' {
			i++
		}
		if i >= len(s) || s[i] != '[' {
			// No bracket found -- skip this token.
			continue
		}
		name := strings.ToLower(s[nameStart:i])

		// Extract contents between brackets with nesting support.
		i++ // skip opening '['
		depth := 1
		contentsStart := i
		for i < len(s) && depth > 0 {
			if s[i] == '[' {
				depth++
			} else if s[i] == ']' {
				depth--
			}
			if depth > 0 {
				i++
			}
		}
		if depth != 0 {
			return sections, fmt.Errorf("unmatched bracket in section %q", name)
		}
		contents := s[contentsStart:i]
		i++ // skip closing ']'

		sections = append(sections, section{name: name, contents: contents})
	}

	return sections, nil
}

// parseRusageContents parses the contents of an LSF rusage[] section into
// a slice of RusageEntry. Rusage contents are colon-separated resource
// specifications, each in the form "resource=value" with optional
// ":duration=N" and ":decay=N" modifiers.
//
// Example: "mem=4000:duration=1" -> [{Resource:"mem", Value:"4000", Duration:1}]
// Example: "mem=4000:tmp=2000" -> [{Resource:"mem", Value:"4000"}, {Resource:"tmp", Value:"2000"}]
// Example: "mem=4000:duration=10:decay=1" -> [{Resource:"mem", Value:"4000", Duration:10, Decay:1}]
func parseRusageContents(contents string) ([]ir.RusageEntry, error) {
	contents = strings.TrimSpace(contents)
	if contents == "" {
		return nil, nil
	}

	// Split on ":" to get tokens. We need to associate duration/decay with
	// the most recent resource entry.
	tokens := strings.Split(contents, ":")
	var entries []ir.RusageEntry
	var current *ir.RusageEntry

	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}

		eqIdx := strings.Index(token, "=")
		if eqIdx < 0 {
			// Token without "=" -- skip.
			continue
		}

		key := strings.TrimSpace(token[:eqIdx])
		value := strings.TrimSpace(token[eqIdx+1:])

		switch key {
		case "duration":
			if current != nil {
				n, err := strconv.Atoi(value)
				if err == nil {
					current.Duration = n
				}
			}
		case "decay":
			if current != nil {
				n, err := strconv.Atoi(value)
				if err == nil {
					current.Decay = n
				}
			}
		default:
			// New resource entry.
			if current != nil {
				entries = append(entries, *current)
			}
			current = &ir.RusageEntry{
				Resource: key,
				Value:    value,
			}
		}
	}

	if current != nil {
		entries = append(entries, *current)
	}

	return entries, nil
}

// MergeLSFResourceReqs merges multiple LSF -R resource requirements into a
// single combined ResourceRequirement. This handles the LSF convention of
// specifying multiple -R flags on the same job.
//
// Merge rules:
//   - select: joined with " && "
//   - rusage: entries concatenated
//   - span, order, same: last non-empty value wins
//   - Raw: joined with "; "
func MergeLSFResourceReqs(reqs []*ir.ResourceRequirement) *ir.ResourceRequirement {
	if len(reqs) == 0 {
		return nil
	}
	if len(reqs) == 1 {
		return reqs[0]
	}

	merged := &ir.ResourceRequirement{}
	var selects []string
	var raws []string

	for _, req := range reqs {
		if req == nil {
			continue
		}

		if req.Select != "" {
			selects = append(selects, req.Select)
		}
		if req.Order != "" {
			merged.Order = req.Order
		}
		if len(req.Rusage) > 0 {
			merged.Rusage = append(merged.Rusage, req.Rusage...)
		}
		if req.Span != "" {
			merged.Span = req.Span
		}
		if req.Same != "" {
			merged.Same = req.Same
		}
		if req.Raw != "" {
			raws = append(raws, req.Raw)
		}
	}

	if len(selects) > 0 {
		merged.Select = strings.Join(selects, " && ")
	}
	if len(raws) > 0 {
		merged.Raw = strings.Join(raws, "; ")
	}

	return merged
}
