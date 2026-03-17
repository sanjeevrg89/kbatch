// Package gridengine provides a Sun/Oracle Grid Engine scheduler parser
// implementing the hpcparser.Parser interface. This package parses #$ directives
// from Grid Engine job scripts and produces scheduler-agnostic JobSpec structures.
package gridengine

// DirectiveMapping maps Grid Engine directives to JobSpec fields.
type DirectiveMapping struct {
	// GEFlag is the directive flag (e.g., "-N", "-q", "-pe").
	GEFlag string

	// JobSpecField is the target JobSpec field path.
	JobSpecField string

	// Parser hints at how to parse the value.
	Parser string
}

// gridengineDirectives maps all supported Grid Engine directives to JobSpec field targets.
var gridengineDirectives = []DirectiveMapping{
	{GEFlag: "-N", JobSpecField: "JobName", Parser: "string"},
	{GEFlag: "-q", JobSpecField: "Queue", Parser: "string"},
	{GEFlag: "-A", JobSpecField: "Account", Parser: "string"},
	{GEFlag: "-P", JobSpecField: "Account", Parser: "string"},
	{GEFlag: "-pe", JobSpecField: "Resources", Parser: "pe"},
	{GEFlag: "-l", JobSpecField: "Resources", Parser: "resource_list"},
	{GEFlag: "-o", JobSpecField: "OutputFile", Parser: "string"},
	{GEFlag: "-e", JobSpecField: "ErrorFile", Parser: "string"},
	{GEFlag: "-M", JobSpecField: "MailUser", Parser: "string"},
	{GEFlag: "-m", JobSpecField: "MailType", Parser: "string"},
	{GEFlag: "-hold_jid", JobSpecField: "Dependencies", Parser: "dependencies"},
	{GEFlag: "-t", JobSpecField: "ArrayIndex", Parser: "string"},
	{GEFlag: "-tc", JobSpecField: "Extensions.ArrayThrottle", Parser: "int"},
	{GEFlag: "-cwd", JobSpecField: "WorkingDirectory", Parser: "cwd"},
}
