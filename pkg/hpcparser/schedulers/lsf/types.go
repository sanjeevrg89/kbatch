// Package lsf provides an IBM Spectrum LSF scheduler parser implementing the
// hpcparser.Parser interface. This package parses #BSUB directives from LSF
// job scripts and produces scheduler-agnostic JobSpec structures.
package lsf

// DirectiveMapping maps BSUB directives to JobSpec fields.
type DirectiveMapping struct {
	// BSUBFlag is the directive flag (e.g., "-J", "-q", "-n").
	BSUBFlag string

	// JobSpecField is the target JobSpec field path.
	JobSpecField string

	// Parser hints at how to parse the value.
	Parser string
}

// lsfDirectives maps all supported BSUB directives to their JobSpec field targets.
var lsfDirectives = []DirectiveMapping{
	{BSUBFlag: "-J", JobSpecField: "JobName", Parser: "string"},
	{BSUBFlag: "-q", JobSpecField: "Queue", Parser: "string"},
	{BSUBFlag: "-P", JobSpecField: "Account", Parser: "string"},
	{BSUBFlag: "-n", JobSpecField: "Resources.CpuCount", Parser: "int"},
	{BSUBFlag: "-R", JobSpecField: "Constraints", Parser: "string"},
	{BSUBFlag: "-W", JobSpecField: "Resources.Walltime", Parser: "duration"},
	{BSUBFlag: "-M", JobSpecField: "Resources.Memory", Parser: "memory"},
	{BSUBFlag: "-o", JobSpecField: "OutputFile", Parser: "string"},
	{BSUBFlag: "-e", JobSpecField: "ErrorFile", Parser: "string"},
	{BSUBFlag: "-u", JobSpecField: "MailUser", Parser: "string"},
	{BSUBFlag: "-B", JobSpecField: "MailType", Parser: "string"},
	{BSUBFlag: "-N", JobSpecField: "MailType", Parser: "string"},
	{BSUBFlag: "-w", JobSpecField: "Dependencies", Parser: "dependencies"},
	{BSUBFlag: "-gpu", JobSpecField: "Resources.GpuCount", Parser: "gpu"},
	{BSUBFlag: "-cwd", JobSpecField: "WorkingDirectory", Parser: "cwd"},
	{BSUBFlag: "-x", JobSpecField: "Extensions.Exclusive", Parser: "bool"},
}
