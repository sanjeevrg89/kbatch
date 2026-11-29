// Package symphony provides an IBM Spectrum Symphony scheduler parser implementing
// the hpcparser.Parser interface. This package parses Symphony application profile
// directives and soam submission parameters from job scripts and produces
// scheduler-agnostic JobSpec structures.
package symphony

// DirectiveMapping maps Symphony directives to JobSpec fields.
type DirectiveMapping struct {
	// SymKey is the Symphony directive key (e.g., "app_name", "slots").
	SymKey string

	// JobSpecField is the target JobSpec field path.
	JobSpecField string

	// Parser hints at how to parse the value.
	Parser string
}

// symphonyDirectives maps all supported Symphony directives to JobSpec field targets.
// Symphony uses XML-based application profiles and soamsub parameters.
// In shell scripts, directives appear as:
//
//	#SYM app_name = MyApp
//	#SYM slots = 16
//
// or as soamsub flags:
//
//	soamsub -app MyApp -slots 16
var symphonyDirectives = []DirectiveMapping{
	// Job identification
	{SymKey: "app_name", JobSpecField: "JobName", Parser: "string"},
	{SymKey: "job_name", JobSpecField: "JobName", Parser: "string"},

	// Queue and account
	{SymKey: "consumer", JobSpecField: "Queue", Parser: "string"},
	{SymKey: "service_name", JobSpecField: "Account", Parser: "string"},

	// Resources
	{SymKey: "slots", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{SymKey: "min_slots", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{SymKey: "max_slots", JobSpecField: "Extensions.MaxSlots", Parser: "int"},
	{SymKey: "hosts", JobSpecField: "Resources.NodeCount", Parser: "int"},
	{SymKey: "mem_limit", JobSpecField: "Resources.Memory", Parser: "memory"},
	{SymKey: "wall_clock_limit", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{SymKey: "run_time_limit", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{SymKey: "gpu", JobSpecField: "Resources.GpuCount", Parser: "int"},
	{SymKey: "ngpus", JobSpecField: "Resources.GpuCount", Parser: "int"},

	// Output and error files
	{SymKey: "stdout", JobSpecField: "OutputFile", Parser: "string"},
	{SymKey: "stderr", JobSpecField: "ErrorFile", Parser: "string"},

	// Working directory
	{SymKey: "workdir", JobSpecField: "WorkingDirectory", Parser: "string"},
	{SymKey: "cwd", JobSpecField: "WorkingDirectory", Parser: "string"},

	// Notifications
	{SymKey: "notify_user", JobSpecField: "MailUser", Parser: "string"},
	{SymKey: "notification", JobSpecField: "MailType", Parser: "string"},

	// Dependencies
	{SymKey: "dependency", JobSpecField: "Dependencies", Parser: "dependencies"},

	// Scheduler-specific extensions
	{SymKey: "priority", JobSpecField: "Extensions.Priority", Parser: "int"},
	{SymKey: "exclusive", JobSpecField: "Extensions.Exclusive", Parser: "bool"},
	{SymKey: "requeue", JobSpecField: "Extensions.Requeue", Parser: "bool"},
	{SymKey: "preemptable", JobSpecField: "Extensions.Preemptable", Parser: "bool"},
	{SymKey: "rerunnable", JobSpecField: "Extensions.Rerunnable", Parser: "bool"},
	{SymKey: "resource_group", JobSpecField: "Extensions.ResourceGroup", Parser: "string"},
	{SymKey: "app_profile", JobSpecField: "Extensions.AppProfile", Parser: "string"},
}
