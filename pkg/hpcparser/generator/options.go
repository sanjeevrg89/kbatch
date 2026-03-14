package generator

// GenerateConfig holds the internal configuration for a Generate call.
// It is populated via functional options.
type GenerateConfig struct {
	// Strict enables strict generation mode where untranslatable features
	// cause errors instead of being silently skipped.
	Strict bool

	// IncludeProvenance controls whether a provenance comment header is
	// included at the top of the generated script. Default: true.
	IncludeProvenance bool

	// TranslateEnvVars controls whether scheduler-specific environment
	// variables in the script body are translated to the target scheduler's
	// equivalents. Default: true.
	TranslateEnvVars bool

	// SourceScheduler is the name of the scheduler that originally produced
	// the JobSpec (used for provenance and env var translation).
	SourceScheduler string

	// SourceFile is the original filename (used for provenance comments).
	SourceFile string
}

// GenerateOption is a functional option for configuring a Generate call.
type GenerateOption func(*GenerateConfig)

// DefaultConfig returns a GenerateConfig with sensible defaults:
// provenance enabled, env var translation enabled, strict disabled.
func DefaultConfig() *GenerateConfig {
	return &GenerateConfig{
		Strict:            false,
		IncludeProvenance: true,
		TranslateEnvVars:  true,
	}
}

// WithStrict enables strict generation mode. In strict mode, features
// that cannot be translated to the target scheduler cause errors.
func WithStrict() GenerateOption {
	return func(cfg *GenerateConfig) {
		cfg.Strict = true
	}
}

// WithoutProvenance disables the provenance comment header in the
// generated script output.
func WithoutProvenance() GenerateOption {
	return func(cfg *GenerateConfig) {
		cfg.IncludeProvenance = false
	}
}

// WithoutEnvVarTranslation disables automatic environment variable
// translation in the script body.
func WithoutEnvVarTranslation() GenerateOption {
	return func(cfg *GenerateConfig) {
		cfg.TranslateEnvVars = false
	}
}

// WithSourceScheduler sets the source scheduler name for provenance
// and environment variable translation context.
func WithSourceScheduler(s string) GenerateOption {
	return func(cfg *GenerateConfig) {
		cfg.SourceScheduler = s
	}
}

// WithSourceFile sets the original source filename for provenance comments.
func WithSourceFile(f string) GenerateOption {
	return func(cfg *GenerateConfig) {
		cfg.SourceFile = f
	}
}

// ApplyOptions applies the given GenerateOption functions to a default
// GenerateConfig and returns the result.
func ApplyOptions(opts ...GenerateOption) *GenerateConfig {
	cfg := DefaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}
	return cfg
}
