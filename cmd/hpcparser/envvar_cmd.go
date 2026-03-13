package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/envvar"
	"github.com/spf13/cobra"
)

// allSchedulerIDs lists all schedulers in display order.
var allSchedulerIDs = []envvar.SchedulerID{
	envvar.Slurm, envvar.PBS, envvar.LSF,
	envvar.GridEngine, envvar.HTCondor, envvar.LoadLeveler,
}

// envvarCmd is the top-level envvar subcommand group.
var envvarCmd = &cobra.Command{
	Use:   "envvar",
	Short: "Environment variable cross-reference tools",
	Long: `Cross-reference environment variables across HPC schedulers.

Look up variable equivalents, list known variables, and translate
variable names between schedulers.

Examples:
  hpcparser envvar lookup SLURM_JOB_ID
  hpcparser envvar lookup SLURM_JOB_ID --target pbs
  hpcparser envvar lookup PBS_JOBID --json
  hpcparser envvar list
  hpcparser envvar list --scheduler slurm --class runtime`,
}

// Flags for lookup subcommand
var (
	lookupSource string
	lookupTarget string
	lookupJSON   bool
)

var lookupCmd = &cobra.Command{
	Use:   "lookup <variable>",
	Short: "Look up a scheduler environment variable",
	Long: `Look up a scheduler environment variable and show its cross-reference
equivalents across all schedulers.

If --source is not given, the variable is auto-detected across all schedulers.
If --target is given, only the equivalent in that scheduler is shown.

Examples:
  hpcparser envvar lookup SLURM_JOB_ID
  hpcparser envvar lookup PBS_JOBID --target slurm
  hpcparser envvar lookup SLURM_JOB_ID --json`,
	Args: cobra.ExactArgs(1),
	RunE: runLookup,
}

// Flags for list subcommand
var (
	listScheduler string
	listClass     string
	listJSON      bool
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all known environment variables",
	Long: `List all known scheduler environment variables from the cross-reference table.

Optionally filter by scheduler or classification.

Examples:
  hpcparser envvar list
  hpcparser envvar list --scheduler slurm
  hpcparser envvar list --class runtime
  hpcparser envvar list --json`,
	RunE: runList,
}

func init() {
	lookupCmd.Flags().StringVarP(&lookupSource, "source", "s", "", "Source scheduler (auto-detect if not given)")
	lookupCmd.Flags().StringVarP(&lookupTarget, "target", "t", "", "Target scheduler (show all if not given)")
	lookupCmd.Flags().BoolVar(&lookupJSON, "json", false, "Output as JSON")

	listCmd.Flags().StringVar(&listScheduler, "scheduler", "", "Filter to specific scheduler")
	listCmd.Flags().StringVar(&listClass, "class", "", "Filter by class (derivable, runtime)")
	listCmd.Flags().BoolVar(&listJSON, "json", false, "Output as JSON")

	envvarCmd.AddCommand(lookupCmd)
	envvarCmd.AddCommand(listCmd)
}

// parseSchedulerID converts a string to SchedulerID, returning an error for unknowns.
func parseSchedulerID(s string) (envvar.SchedulerID, error) {
	sid := envvar.SchedulerID(strings.ToLower(s))
	for _, id := range allSchedulerIDs {
		if id == sid {
			return sid, nil
		}
	}
	return "", fmt.Errorf("unknown scheduler: %q (valid: slurm, pbs, lsf, gridengine, htcondor, loadleveler)", s)
}

func runLookup(cmd *cobra.Command, args []string) error {
	varName := args[0]

	var entry *envvar.EnvVarEntry
	var sourceID envvar.SchedulerID

	if lookupSource != "" {
		// Look up in a specific scheduler.
		sid, err := parseSchedulerID(lookupSource)
		if err != nil {
			return err
		}
		sourceID = sid
		e, ok := envvar.LookupBySchedulerVar(sid, varName)
		if !ok {
			fmt.Fprintf(os.Stderr, "Unknown variable: %s (in scheduler %s)\n", varName, sid)
			os.Exit(1)
		}
		entry = e
	} else {
		// Auto-detect: try all schedulers.
		for _, sid := range allSchedulerIDs {
			e, ok := envvar.LookupBySchedulerVar(sid, varName)
			if ok {
				entry = e
				sourceID = sid
				break
			}
		}
		if entry == nil {
			// Also try as canonical name.
			e, ok := envvar.LookupByCanonical(strings.ToLower(varName))
			if ok {
				entry = e
			} else {
				fmt.Fprintf(os.Stderr, "Unknown variable: %s\n", varName)
				os.Exit(1)
			}
		}
	}

	// Apply target filter if given.
	if lookupTarget != "" {
		targetSID, err := parseSchedulerID(lookupTarget)
		if err != nil {
			return err
		}
		targetName, ok := entry.Names[targetSID]
		if !ok || targetName == "" {
			fmt.Fprintf(os.Stderr, "No equivalent for %s in %s\n", varName, targetSID)
			os.Exit(1)
		}

		if lookupJSON {
			return outputJSON(map[string]interface{}{
				"variable":  varName,
				"source":    string(sourceID),
				"canonical": entry.Canonical,
				"class":     entry.Class.String(),
				"target": map[string]string{
					"scheduler": string(targetSID),
					"variable":  targetName,
				},
			})
		}

		fmt.Printf("%s -> %s (%s)\n", varName, targetName, targetSID)
		fmt.Printf("  Canonical: %s\n", entry.Canonical)
		fmt.Printf("  Class:     %s\n", entry.Class.String())
		return nil
	}

	// Show all equivalents.
	if lookupJSON {
		names := make(map[string]string)
		for sid, name := range entry.Names {
			if name != "" {
				names[string(sid)] = name
			}
		}
		return outputJSON(map[string]interface{}{
			"canonical":   entry.Canonical,
			"class":       entry.Class.String(),
			"description": entry.Description,
			"names":       names,
		})
	}

	// Human-readable table.
	fmt.Printf("Variable: %s\n", varName)
	fmt.Printf("Canonical: %s\n", entry.Canonical)
	fmt.Printf("Class: %s\n", entry.Class.String())
	if entry.Description != "" {
		fmt.Printf("Description: %s\n", entry.Description)
	}
	if entry.DerivableFrom != "" {
		fmt.Printf("Derivable from: %s\n", entry.DerivableFrom)
	}
	fmt.Println()

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "SCHEDULER\tVARIABLE")
	fmt.Fprintln(w, "---------\t--------")
	for _, sid := range allSchedulerIDs {
		name, ok := entry.Names[sid]
		if ok && name != "" {
			marker := ""
			if sid == sourceID {
				marker = " <-"
			}
			fmt.Fprintf(w, "%s\t%s%s\n", sid, name, marker)
		} else {
			fmt.Fprintf(w, "%s\t(none)\n", sid)
		}
	}
	w.Flush()

	return nil
}

func runList(cmd *cobra.Command, args []string) error {
	entries := envvar.GlobalTable.Entries()

	// Apply filters.
	var filtered []envvar.EnvVarEntry
	for _, e := range entries {
		// Class filter.
		if listClass != "" {
			if e.Class.String() != listClass {
				continue
			}
		}
		// Scheduler filter: only include entries that have a name for the scheduler.
		if listScheduler != "" {
			sid, err := parseSchedulerID(listScheduler)
			if err != nil {
				return err
			}
			name, ok := e.Names[sid]
			if !ok || name == "" {
				continue
			}
		}
		filtered = append(filtered, e)
	}

	if lookupJSON || listJSON {
		type jsonEntry struct {
			Canonical     string            `json:"canonical"`
			Class         string            `json:"class"`
			Description   string            `json:"description,omitempty"`
			DerivableFrom string            `json:"derivable_from,omitempty"`
			Names         map[string]string `json:"names"`
		}
		var out []jsonEntry
		for _, e := range filtered {
			names := make(map[string]string)
			for sid, name := range e.Names {
				if name != "" {
					if listScheduler != "" {
						s, _ := parseSchedulerID(listScheduler)
						if sid != s {
							continue
						}
					}
					names[string(sid)] = name
				}
			}
			out = append(out, jsonEntry{
				Canonical:     e.Canonical,
				Class:         e.Class.String(),
				Description:   e.Description,
				DerivableFrom: e.DerivableFrom,
				Names:         names,
			})
		}
		return outputJSON(out)
	}

	// Human-readable table.
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	if listScheduler != "" {
		sid, _ := parseSchedulerID(listScheduler)
		fmt.Fprintf(w, "CANONICAL\tVARIABLE (%s)\tCLASS\n", sid)
		fmt.Fprintln(w, "---------\t--------\t-----")
		for _, e := range filtered {
			name := e.Names[sid]
			fmt.Fprintf(w, "%s\t%s\t%s\n", e.Canonical, name, e.Class.String())
		}
	} else {
		fmt.Fprintln(w, "CANONICAL\tCLASS\tDESCRIPTION")
		fmt.Fprintln(w, "---------\t-----\t-----------")
		for _, e := range filtered {
			desc := e.Description
			if len(desc) > 50 {
				desc = desc[:47] + "..."
			}
			fmt.Fprintf(w, "%s\t%s\t%s\n", e.Canonical, e.Class.String(), desc)
		}
	}
	w.Flush()

	return nil
}

// outputJSON writes v as pretty-printed JSON to stdout.
func outputJSON(v interface{}) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
