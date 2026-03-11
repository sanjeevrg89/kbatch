package constraint

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

// ParsePBSChunks parses a PBS select= directive value into a slice of Chunk
// objects. PBS select directives use "+" to separate heterogeneous chunks and
// ":" to separate key=value resource specifications within each chunk.
//
// Example: "6:ncpus=2:mem=4gb+3:ncpus=8:ngpus=2" produces two chunks.
//
// The first token in each chunk (before the first ":") is the count. Known
// resource keys (ncpus, mem, ngpus, mpiprocs) are mapped to named Chunk
// fields; all other keys go into the Custom map.
//
// Returns partial results if individual chunks have parse errors.
func ParsePBSChunks(selectValue string) ([]ir.Chunk, error) {
	selectValue = strings.TrimSpace(selectValue)
	if selectValue == "" {
		return nil, fmt.Errorf("empty select value")
	}

	parts := strings.Split(selectValue, "+")
	chunks := make([]ir.Chunk, 0, len(parts))
	var errs []string

	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			errs = append(errs, fmt.Sprintf("chunk %d: empty chunk", i))
			continue
		}

		chunk, err := parseSingleChunk(part)
		if err != nil {
			errs = append(errs, fmt.Sprintf("chunk %d: %v", i, err))
			// Still add partial result if we got something.
			if chunk.Count > 0 || chunk.NCpus > 0 {
				chunks = append(chunks, chunk)
			}
			continue
		}
		chunks = append(chunks, chunk)
	}

	if len(errs) > 0 {
		return chunks, fmt.Errorf("parse errors: %s", strings.Join(errs, "; "))
	}
	return chunks, nil
}

// parseSingleChunk parses one chunk specification like "6:ncpus=2:mem=4gb".
func parseSingleChunk(s string) (ir.Chunk, error) {
	tokens := strings.Split(s, ":")
	if len(tokens) == 0 {
		return ir.Chunk{}, fmt.Errorf("empty chunk specification")
	}

	var chunk ir.Chunk
	var errs []string

	// First token is the count.
	count, err := strconv.Atoi(strings.TrimSpace(tokens[0]))
	if err != nil {
		return ir.Chunk{}, fmt.Errorf("invalid count %q: %w", tokens[0], err)
	}
	if count < 1 {
		return ir.Chunk{}, fmt.Errorf("count must be positive, got %d", count)
	}
	chunk.Count = count

	// Remaining tokens are key=value pairs.
	for _, token := range tokens[1:] {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}

		eqIdx := strings.Index(token, "=")
		if eqIdx < 0 {
			errs = append(errs, fmt.Sprintf("missing '=' in %q", token))
			continue
		}

		key := strings.ToLower(strings.TrimSpace(token[:eqIdx]))
		value := strings.TrimSpace(token[eqIdx+1:])

		switch key {
		case "ncpus":
			n, err := strconv.Atoi(value)
			if err != nil {
				errs = append(errs, fmt.Sprintf("invalid ncpus %q: %v", value, err))
			} else {
				chunk.NCpus = n
			}
		case "mem":
			chunk.Mem = value
		case "ngpus":
			n, err := strconv.Atoi(value)
			if err != nil {
				errs = append(errs, fmt.Sprintf("invalid ngpus %q: %v", value, err))
			} else {
				chunk.NGpus = n
			}
		case "mpiprocs":
			n, err := strconv.Atoi(value)
			if err != nil {
				errs = append(errs, fmt.Sprintf("invalid mpiprocs %q: %v", value, err))
			} else {
				chunk.MpiProcs = n
			}
		default:
			if chunk.Custom == nil {
				chunk.Custom = make(map[string]string)
			}
			chunk.Custom[key] = value
		}
	}

	if len(errs) > 0 {
		return chunk, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return chunk, nil
}

// ParsePBSPlacement parses a PBS place= directive value into a Placement
// struct. The directive consists of colon-separated components specifying
// arrangement, sharing, and optional group-by constraints.
//
// Example: "scatter:excl" produces Placement{Arrangement: "scatter", Sharing: "excl"}.
// Example: "pack:group=switch" produces Placement{Arrangement: "pack", GroupBy: "switch"}.
func ParsePBSPlacement(placeValue string) (*ir.Placement, error) {
	placeValue = strings.TrimSpace(placeValue)
	if placeValue == "" {
		return nil, fmt.Errorf("empty place value")
	}

	placement := &ir.Placement{}
	components := strings.Split(placeValue, ":")

	for _, comp := range components {
		comp = strings.TrimSpace(comp)
		if comp == "" {
			continue
		}

		// Check for group=value.
		if strings.HasPrefix(comp, "group=") {
			placement.GroupBy = strings.TrimPrefix(comp, "group=")
			continue
		}

		// Check for known arrangement types.
		switch ir.PlacementType(comp) {
		case ir.PlacementPack, ir.PlacementScatter, ir.PlacementFree:
			placement.Arrangement = ir.PlacementType(comp)
		case ir.PlacementExcl:
			// "excl" can appear as arrangement or sharing depending on context.
			// If no arrangement is set yet, treat as arrangement; otherwise sharing.
			if placement.Arrangement == "" {
				placement.Arrangement = ir.PlacementExcl
			} else {
				placement.Sharing = comp
			}
		default:
			// Sharing values: excl, shared, exclhost, default.
			switch comp {
			case "shared", "exclhost", "default":
				placement.Sharing = comp
			default:
				// Unknown component -- could be a site extension.
				// Best-effort: if no arrangement, treat as arrangement.
				if placement.Arrangement == "" {
					placement.Arrangement = ir.PlacementType(comp)
				} else if placement.Sharing == "" {
					placement.Sharing = comp
				}
			}
		}
	}

	return placement, nil
}
