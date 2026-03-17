package ir

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseArraySpec parses a raw array spec string (e.g. "0-15:2%4" or
// "1,3,5-10,20") into a structured ArraySpec. The format supports:
//   - Single indices: "5"
//   - Ranges: "1-10"
//   - Ranges with step: "1-10:2"
//   - Comma-separated combinations: "1,3,5-10"
//   - Throttle suffix: "1-10%4"
//
// Validation of range semantics (Start <= End) is NOT performed here;
// use ArraySpec.Validate() for that.
func ParseArraySpec(raw string) (*ArraySpec, error) {
	if raw == "" {
		return nil, fmt.Errorf("empty array spec")
	}

	spec := &ArraySpec{Raw: raw}
	work := raw

	// Extract throttle: last "%" followed by remaining string.
	if idx := strings.LastIndex(work, "%"); idx >= 0 {
		throttleStr := work[idx+1:]
		n, err := strconv.Atoi(throttleStr)
		if err != nil {
			return nil, fmt.Errorf("invalid throttle %q: %w", throttleStr, err)
		}
		spec.Throttle = n
		work = work[:idx]
	}

	// Split by comma and parse each segment.
	parts := strings.Split(work, ",")
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		r, err := parseArrayRange(p)
		if err != nil {
			return nil, fmt.Errorf("invalid range %q: %w", p, err)
		}
		spec.Ranges = append(spec.Ranges, r)
	}

	if len(spec.Ranges) == 0 {
		return nil, fmt.Errorf("no valid ranges in array spec %q", raw)
	}

	return spec, nil
}

// parseArrayRange parses a single range segment such as "5", "1-10", or
// "1-10:2". It does not handle throttle or commas.
func parseArrayRange(s string) (ArrayRange, error) {
	// Check for step: "start-end:step"
	var stepStr string
	if idx := strings.LastIndex(s, ":"); idx >= 0 {
		stepStr = s[idx+1:]
		s = s[:idx]
	}

	// Split on "-" for range. We need to handle negative numbers carefully,
	// but HPC array indices are non-negative, so a simple split works.
	dashParts := strings.Split(s, "-")

	var r ArrayRange
	switch len(dashParts) {
	case 1:
		// Single index: "5"
		n, err := strconv.Atoi(dashParts[0])
		if err != nil {
			return r, fmt.Errorf("invalid index %q: %w", dashParts[0], err)
		}
		r.Start = n
		r.End = n
	case 2:
		// Range: "1-10"
		start, err := strconv.Atoi(dashParts[0])
		if err != nil {
			return r, fmt.Errorf("invalid start %q: %w", dashParts[0], err)
		}
		end, err := strconv.Atoi(dashParts[1])
		if err != nil {
			return r, fmt.Errorf("invalid end %q: %w", dashParts[1], err)
		}
		r.Start = start
		r.End = end
	default:
		return r, fmt.Errorf("malformed range %q: too many dashes", s)
	}

	// Parse step if present.
	if stepStr != "" {
		step, err := strconv.Atoi(stepStr)
		if err != nil {
			return r, fmt.Errorf("invalid step %q: %w", stepStr, err)
		}
		r.Step = step
	}

	return r, nil
}

// ParseLSFArraySpec parses an LSF-style array spec of the form
// "name[range]%throttle". It returns the job name, the parsed ArraySpec,
// and any error. Examples:
//   - "myname[1-100]%10" -> name="myname", spec with ranges=[{1,100,0}], throttle=10
//   - "job[1-50]"        -> name="job", spec with ranges=[{1,50,0}], throttle=0
//   - "[1-10]"           -> name="", spec with ranges=[{1,10,0}], throttle=0
func ParseLSFArraySpec(raw string) (string, *ArraySpec, error) {
	openBracket := strings.Index(raw, "[")
	closeBracket := strings.LastIndex(raw, "]")

	if openBracket < 0 || closeBracket < 0 || closeBracket <= openBracket {
		return "", nil, fmt.Errorf("no array index brackets found in %q", raw)
	}

	name := raw[:openBracket]
	inner := raw[openBracket+1 : closeBracket]

	if inner == "" {
		return "", nil, fmt.Errorf("empty array index in %q", raw)
	}

	// Check for throttle after closing bracket: "]%10"
	after := raw[closeBracket+1:]
	if after != "" {
		// Append throttle to inner so ParseArraySpec handles it.
		inner = inner + after
	}

	spec, err := ParseArraySpec(inner)
	if err != nil {
		return "", nil, fmt.Errorf("invalid LSF array spec %q: %w", raw, err)
	}

	return name, spec, nil
}
