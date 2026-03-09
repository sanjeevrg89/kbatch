// Package loadleveler provides an IBM LoadLeveler scheduler parser implementing
// the hpcparser.Parser interface. This package parses # @ directives from
// LoadLeveler job scripts and produces scheduler-agnostic JobSpec structures.
package loadleveler

// DirectiveMapping maps LoadLeveler directives to JobSpec fields.
type DirectiveMapping struct {
	// LLKey is the LoadLeveler directive key (e.g., "job_name", "node").
	LLKey string

	// JobSpecField is the target JobSpec field path.
	JobSpecField string

	// Parser hints at how to parse the value.
	Parser string
}

// loadlevelerDirectives maps all supported LoadLeveler directives to JobSpec field targets.
var loadlevelerDirectives = []DirectiveMapping{
	{LLKey: "job_name", JobSpecField: "JobName", Parser: "string"},
	{LLKey: "class", JobSpecField: "Queue", Parser: "string"},
	{LLKey: "account_no", JobSpecField: "Account", Parser: "string"},
	{LLKey: "node", JobSpecField: "Resources.NodeCount", Parser: "int"},
	{LLKey: "total_tasks", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{LLKey: "tasks_per_node", JobSpecField: "Resources.TasksPerNode", Parser: "int"},
	{LLKey: "wall_clock_limit", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{LLKey: "output", JobSpecField: "OutputFile", Parser: "string"},
	{LLKey: "error", JobSpecField: "ErrorFile", Parser: "string"},
	{LLKey: "notify_user", JobSpecField: "MailUser", Parser: "string"},
	{LLKey: "notification", JobSpecField: "MailType", Parser: "string"},
	{LLKey: "dependency", JobSpecField: "Dependencies", Parser: "dependencies"},
	{LLKey: "initialdir", JobSpecField: "WorkingDirectory", Parser: "string"},
	{LLKey: "job_type", JobSpecField: "Extensions.JobType", Parser: "string"},
	{LLKey: "network.MPI", JobSpecField: "Extensions.Network", Parser: "string"},
	{LLKey: "resources", JobSpecField: "Constraints", Parser: "string"},
}
