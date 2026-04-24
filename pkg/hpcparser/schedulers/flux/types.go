// Package flux provides a Flux Framework scheduler parser implementing
// the hpcparser.Parser interface. This package parses Flux batch script
// directives (#flux:) and flux command invocations from job scripts and
// produces scheduler-agnostic JobSpec structures.
//
// Flux Framework is a CNCF project for hierarchical HPC resource management.
// Jobs are submitted via `flux submit`, `flux run`, or `flux batch` commands.
// Batch scripts use #flux: comment directives with --flag=value syntax.
package flux

// DirectiveMapping maps Flux directives to JobSpec fields.
type DirectiveMapping struct {
	// FluxKey is the Flux directive flag (e.g., "--job-name", "--nodes").
	FluxKey string

	// JobSpecField is the target JobSpec field path.
	JobSpecField string

	// Parser hints at how to parse the value.
	Parser string
}

// fluxDirectives maps all supported Flux directives to JobSpec field targets.
// Flux uses shell script directives in the format:
//
//	#flux: --job-name=my-job
//	#flux: --nodes=4
//
// or as flux command flags:
//
//	flux submit --job-name=my-job --nodes=4 ./my_app
var fluxDirectives = []DirectiveMapping{
	// Job identification
	{FluxKey: "--job-name", JobSpecField: "JobName", Parser: "string"},
	{FluxKey: "-J", JobSpecField: "JobName", Parser: "string"},

	// Queue
	{FluxKey: "--queue", JobSpecField: "Queue", Parser: "string"},
	{FluxKey: "-q", JobSpecField: "Queue", Parser: "string"},

	// Account / bank
	{FluxKey: "--bank", JobSpecField: "Account", Parser: "string"},

	// Resources
	{FluxKey: "--nodes", JobSpecField: "Resources.NodeCount", Parser: "int"},
	{FluxKey: "-N", JobSpecField: "Resources.NodeCount", Parser: "int"},
	{FluxKey: "--ntasks", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{FluxKey: "-n", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{FluxKey: "--cores-per-task", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{FluxKey: "-c", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{FluxKey: "--gpus-per-task", JobSpecField: "Resources.GpuCount", Parser: "int"},
	{FluxKey: "-g", JobSpecField: "Resources.GpuCount", Parser: "int"},
	{FluxKey: "--time", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{FluxKey: "-t", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{FluxKey: "--mem", JobSpecField: "Resources.Memory", Parser: "memory"},

	// Output and error files
	{FluxKey: "--output", JobSpecField: "OutputFile", Parser: "string"},
	{FluxKey: "-o", JobSpecField: "OutputFile", Parser: "string"},
	{FluxKey: "--error", JobSpecField: "ErrorFile", Parser: "string"},
	{FluxKey: "-e", JobSpecField: "ErrorFile", Parser: "string"},

	// Working directory
	{FluxKey: "--cwd", JobSpecField: "WorkingDirectory", Parser: "string"},

	// Dependencies
	{FluxKey: "--dependency", JobSpecField: "Dependencies", Parser: "dependencies"},

	// Scheduler-specific extensions
	{FluxKey: "--urgency", JobSpecField: "Extensions.Urgency", Parser: "int"},
	{FluxKey: "--exclusive", JobSpecField: "Extensions.Exclusive", Parser: "bool"},
	{FluxKey: "--requires", JobSpecField: "Extensions.Requires", Parser: "string"},
	{FluxKey: "--setattr", JobSpecField: "Extensions.SetAttr", Parser: "string"},
	{FluxKey: "--taskmap", JobSpecField: "Extensions.TaskMap", Parser: "string"},
	{FluxKey: "--input", JobSpecField: "Extensions.Input", Parser: "string"},
	{FluxKey: "--label-io", JobSpecField: "Extensions.LabelIO", Parser: "bool"},
	{FluxKey: "--cc", JobSpecField: "Extensions.CarbonCopy", Parser: "string"},
	{FluxKey: "--bcc", JobSpecField: "Extensions.BlindCarbonCopy", Parser: "string"},
}
