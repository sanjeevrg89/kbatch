"""Pydantic V2 models matching Go IR types exactly.

These models deserialize JSON output from the hpcparser Go binary.
Field names use snake_case matching Go's JSON tags directly.

Resources are nested under a `resources` field. Convenience properties
on JobSpec provide flat access (e.g., `spec.node_count`).

Reference:
- pkg/hpcparser/ir/types.go (JobSpec, Resources)
- pkg/hpcparser/ir/directive.go (Directive)
- pkg/hpcparser/parser/detection.go (DetectionResult)
- pkg/hpcparser/errors/errors.go (ValidationError)
"""

from datetime import timedelta
from typing import Any, Dict, List, Optional

from pydantic import BaseModel, Field, field_validator


class Directive(BaseModel):
    """Source provenance for a parsed job directive.

    Matches Go: ir.Directive in directive.go

    Attributes:
        line: Line number in source file (0 for defaults, 1-based for explicit)
        key: Directive name (e.g., 'nodes', 'time')
        value: Parsed value from directive
        raw: Original text from source
        explicit: True if explicitly parsed, False if default
    """

    line: int = Field(ge=0, description="Line number in source file (0 for defaults, 1-based for explicit)")
    column: int = Field(default=0, ge=0, description="Column offset within the line (0 if unknown)")
    end_column: int = Field(default=0, ge=0, description="End column offset within the line (0 if unknown)")
    key: str = Field(description="Directive name (e.g., 'nodes', 'time')")
    value: str = Field(description="Parsed value from directive")
    raw: str = Field(description="Original text from source")
    explicit: bool = Field(
        default=True,
        description="True if explicitly parsed, False if default",
    )


class Resources(BaseModel):
    """Compute resources required by a job.

    Matches Go: ir.Resources in types.go

    Attributes:
        node_count: Number of nodes requested
        cpu_count: Number of CPUs (per node or total, scheduler-dependent)
        gpu_count: Number of GPUs requested
        gpu_type: GPU type requested (e.g., 'a100', 'v100')
        memory: Memory request in raw format (e.g., '4G', '4096M')
        walltime: Wall time limit in nanoseconds (Go time.Duration)
        tasks_per_node: Tasks per node for MPI jobs
    """

    node_count: int = Field(default=0, ge=0, description="Number of nodes requested")
    cpu_count: int = Field(default=0, ge=0, description="Number of CPUs")
    gpu_count: int = Field(default=0, ge=0, description="Number of GPUs requested")
    gpu_type: str = Field(default="", description="GPU type requested (e.g., 'a100', 'v100')")
    memory: str = Field(default="", description="Memory request in raw format (e.g., '4G', '4096M')")
    walltime: int = Field(default=0, ge=0, description="Wall time limit in nanoseconds (Go time.Duration)")
    tasks_per_node: int = Field(default=0, ge=0, description="Tasks per node for MPI jobs")

    @property
    def walltime_timedelta(self) -> timedelta:
        """Convert nanosecond walltime to Python timedelta."""
        return timedelta(microseconds=self.walltime / 1000) if self.walltime else timedelta()


class RusageEntry(BaseModel):
    """Single resource usage reservation within an LSF -R rusage[] section.

    Matches Go: ir.RusageEntry in resource_requirement.go

    Attributes:
        resource: Name of the reserved resource (e.g., 'mem', 'tmp', 'ngpus')
        value: Amount of the resource to reserve (e.g., '4096', '2')
        duration: Reservation duration in minutes (0 = unlimited)
        decay: Whether the reservation decreases over time (0 = no decay)
    """

    resource: str = Field(default="", description="Resource name (e.g., 'mem', 'tmp')")
    value: str = Field(default="", description="Amount to reserve")
    duration: int = Field(default=0, ge=0, description="Duration in minutes (0 = unlimited)")
    decay: int = Field(default=0, ge=0, description="Decay rate (0 = no decay)")

    model_config = {"extra": "ignore"}


class ResourceRequirement(BaseModel):
    """Parsed LSF -R resource requirement string.

    Matches Go: ir.ResourceRequirement in resource_requirement.go

    Attributes:
        select: Boolean expression for host selection
        order: How matching hosts are sorted for allocation
        rusage: Resource usage reservations with optional duration and decay
        span: How tasks are distributed across hosts
        same: Constrain allocation to hosts sharing the same resource value
        raw: Original -R string for round-trip preservation
    """

    select: str = Field(default="", description="Host selection expression")
    order: str = Field(default="", description="Host sort order")
    rusage: List[RusageEntry] = Field(default_factory=list, description="Resource usage reservations")
    span: str = Field(default="", description="Task distribution across hosts")
    same: str = Field(default="", description="Homogeneous resource constraint")
    raw: str = Field(default="", description="Original -R string")

    model_config = {"extra": "ignore"}


class Chunk(BaseModel):
    """Single PBS heterogeneous resource chunk from a select= directive.

    Matches Go: ir.Chunk in chunk.go

    Attributes:
        count: Number of this chunk type requested
        ncpus: Number of CPUs per chunk
        mem: Memory requirement as a string (e.g., '4gb')
        ngpus: Number of GPUs per chunk
        mpiprocs: Number of MPI processes per chunk
        custom: Additional resource key-value pairs
    """

    count: int = Field(default=0, ge=0, description="Number of chunks")
    ncpus: int = Field(default=0, ge=0, description="CPUs per chunk")
    mem: str = Field(default="", description="Memory requirement (e.g., '4gb')")
    ngpus: int = Field(default=0, ge=0, description="GPUs per chunk")
    mpiprocs: int = Field(default=0, ge=0, description="MPI processes per chunk")
    custom: Dict[str, str] = Field(default_factory=dict, description="Additional resources")

    model_config = {"extra": "ignore"}


class Placement(BaseModel):
    """Parsed PBS -l place= directive controlling chunk distribution.

    Matches Go: ir.Placement in chunk.go

    Attributes:
        arrangement: Placement strategy (pack, scatter, free, excl)
        sharing: Whether resources are shared (excl, shared, exclhost)
        group_by: Constrain placement to nodes sharing a common resource
    """

    arrangement: str = Field(default="", description="Placement strategy")
    sharing: str = Field(default="", description="Resource sharing mode")
    group_by: str = Field(default="", description="Group placement constraint")

    model_config = {"extra": "ignore"}


class ConstraintExpr(BaseModel):
    """AST node for a parsed Slurm --constraint expression.

    Matches Go: ir.ConstraintExpr in constraint.go

    Leaf nodes have feature set (and optionally count). Interior nodes have
    op and children set. The raw field is only populated on the root node.

    Attributes:
        op: Operator combining children ('&', '|', 'match_or'). Empty for leaves.
        feature: Feature name for leaf nodes (e.g., 'gpu', 'haswell')
        count: Optional multiplier from Slurm's *N syntax (0 = none)
        children: Sub-expressions for interior nodes
        raw: Original constraint string (root node only)
    """

    op: str = Field(default="", description="Operator ('&', '|', 'match_or')")
    feature: str = Field(default="", description="Feature name (leaf nodes)")
    count: int = Field(default=0, ge=0, description="Multiplier from *N syntax")
    children: Optional[List["ConstraintExpr"]] = Field(default=None, description="Sub-expressions")
    raw: str = Field(default="", description="Original constraint string (root only)")

    model_config = {"extra": "ignore"}

    @property
    def is_leaf(self) -> bool:
        """True if this is a leaf node (has feature, no operator)."""
        return self.op == "" and self.feature != ""

    @property
    def is_and(self) -> bool:
        """True if this is an AND operator node."""
        return self.op == "&"

    @property
    def is_or(self) -> bool:
        """True if this is an OR operator node."""
        return self.op == "|"

    @property
    def is_match_or(self) -> bool:
        """True if this is a MatchOr (bracket notation) node."""
        return self.op == "match_or"

    def flat_features(self) -> tuple:
        """Return flat feature list if this is a simple AND-only chain.

        Returns (features, True) for AND-only expressions.
        Returns ([], False) for expressions containing OR, MatchOr, or grouping.

        Matches Go: ConstraintExpr.FlatFeatures()
        """
        # Single leaf node.
        if self.op == "" and self.feature != "":
            return ([self.feature], True)
        # Only AND chains qualify.
        if self.op != "&":
            return ([], False)
        features = []
        for child in (self.children or []):
            if child.op != "" or child.feature == "":
                return ([], False)
            features.append(child.feature)
        if not features:
            return ([], False)
        return (features, True)


class ArrayRange(BaseModel):
    """Single contiguous range within an array job specification.

    Matches Go: ir.ArrayRange in array.go

    Attributes:
        start: Range start index (inclusive)
        end: Range end index (inclusive)
        step: Step size (0 = default 1)
    """

    start: int = Field(default=0, description="Range start index")
    end: int = Field(default=0, description="Range end index")
    step: int = Field(default=0, ge=0, description="Step size (0 = default 1)")

    model_config = {"extra": "ignore"}


class ArraySpec(BaseModel):
    """Parsed representation of an array job specification.

    Matches Go: ir.ArraySpec in array.go

    Attributes:
        ranges: Array range segments
        throttle: Max concurrent tasks (0 = unlimited)
        name: LSF job name from -J syntax
        raw: Original array spec string
    """

    ranges: Optional[List[ArrayRange]] = Field(default=None, description="Array range segments")
    throttle: int = Field(default=0, ge=0, description="Max concurrent tasks (0 = unlimited)")
    name: str = Field(default="", description="LSF job name")
    raw: str = Field(default="", description="Original array spec string")

    model_config = {"extra": "ignore"}

    @property
    def count(self) -> int:
        """Total number of indices without expanding. Matches Go: ArraySpec.Count()."""
        if not self.ranges:
            return 0
        total = 0
        for r in self.ranges:
            step = r.step if r.step > 0 else 1
            if r.end >= r.start:
                total += (r.end - r.start) // step + 1
        return total


class DependencyExpr(BaseModel):
    """AST node for a parsed job dependency expression.

    Matches Go: ir.DependencyExpr in dependency.go

    Leaf nodes have type set (and optionally targets). Interior nodes have
    op and children set. The raw field is only populated on the root node.

    Attributes:
        op: Boolean operator ('and', 'or', 'not'). Empty for leaves.
        type: Dependency type (e.g., 'afterok', 'singleton')
        targets: Target job IDs/names
        negate: Negate the condition
        exit_code: Exit code condition (LSF/LoadLeveler)
        children: Sub-expressions for interior nodes
        raw: Original dependency string (root only)
    """

    op: str = Field(default="", description="Boolean operator ('and', 'or', 'not')")
    type: str = Field(default="", description="Dependency type (e.g., 'afterok')")
    targets: Optional[List[str]] = Field(default=None, description="Target job IDs/names")
    negate: bool = Field(default=False, description="Negate the condition")
    exit_code: int = Field(default=0, description="Exit code condition")
    children: Optional[List["DependencyExpr"]] = Field(default=None, description="Sub-expressions")
    raw: str = Field(default="", description="Original dependency string (root only)")

    model_config = {"extra": "ignore"}

    @property
    def is_leaf(self) -> bool:
        """True if this is a leaf node (has type, no operator)."""
        return self.op == "" and self.type != ""


class DetectedVar(BaseModel):
    """Detected scheduler-specific environment variable in script content.

    Matches Go: ir.DetectedVar in types.go

    Attributes:
        name: Variable name (e.g., SLURM_JOB_ID)
        scheduler: Source scheduler ID (e.g., "slurm", "pbs")
        canonical: Canonical name (e.g., "job_id")
        class_: Classification: "derivable" or "runtime"
        line: Line number (1-based)
        column: Column offset (1-based)
    """

    name: str = Field(default="", description="Variable name (e.g., SLURM_JOB_ID)")
    scheduler: str = Field(default="", description="Source scheduler ID")
    canonical: str = Field(default="", description="Canonical name (e.g., job_id)")
    class_: str = Field(default="", alias="class", description="Classification: derivable or runtime")
    line: int = Field(default=0, ge=0, description="Line number (1-based)")
    column: int = Field(default=0, ge=0, description="Column offset (1-based)")

    model_config = {"extra": "ignore", "populate_by_name": True}


class JobSpec(BaseModel):
    """Scheduler-agnostic job specification.

    Matches Go: ir.JobSpec in types.go with nested Resources.
    Resources are nested under a `resources` field. Convenience properties
    provide flat access (e.g., `spec.node_count`).

    Note: Walltime is stored as nanoseconds (Go time.Duration JSON encoding).
    Use the walltime_timedelta property for a human-readable timedelta.

    Attributes:
        source_scheduler: Which scheduler produced this JobSpec
        job_name: Name of the job
        queue: Queue/partition name
        account: Account to charge for resources
        qos: Quality of Service level
        resources: Compute resources (nested object)
        output_file: Path to standard output file
        error_file: Path to standard error file
        working_directory: Directory where job will execute
        mail_user: Email address for notifications
        mail_type: When to send email notifications
        dependencies: List of job IDs that must complete first
        constraints: Constraint expressions
        array_index: Raw array job index range
        script_body: Raw script content
        environment: Environment variables to set
        extensions: Scheduler-specific fields
        directives: Source provenance for parsed directives
    """

    # Source tracking
    source_scheduler: str = Field(
        default="",
        description="Which scheduler produced this JobSpec",
    )

    # Job identity
    job_name: str = Field(default="", description="Name of the job")
    queue: str = Field(default="", description="Queue/partition name")
    account: str = Field(default="", description="Account to charge")
    qos: str = Field(default="", description="Quality of Service level")

    # Resources (nested)
    resources: Resources = Field(
        default_factory=Resources,
        description="Compute resources",
    )

    # File paths
    output_file: str = Field(default="", description="Path to standard output file")
    error_file: str = Field(default="", description="Path to standard error file")
    working_directory: str = Field(default="", description="Directory where job will execute")

    # Notifications
    mail_user: str = Field(default="", description="Email address for notifications")
    mail_type: str = Field(default="", description="When to send email (e.g., 'BEGIN,END,FAIL')")

    # Scheduling
    dependencies: Optional[List[str]] = Field(
        default=None,
        description="Job IDs that must complete first",
    )

    # Structured dependency expression (Phase 21)
    dependency_expr: Optional[DependencyExpr] = Field(
        default=None,
        description="Parsed dependency expression AST",
    )

    @field_validator("dependencies", mode="before")
    @classmethod
    def _validate_dependencies(cls, v):
        """Handle null from Go JSON by converting to empty list."""
        if v is None:
            return []
        return v

    constraints: str = Field(default="", description="Constraint expressions")

    # Structured constraint types (Phase 17)
    constraint_expr: Optional[ConstraintExpr] = Field(
        default=None,
        description="Parsed AST of Slurm --constraint expression",
    )
    chunks: Optional[List[Chunk]] = Field(
        default=None,
        description="PBS heterogeneous resource chunks from select=",
    )
    placement: Optional[Placement] = Field(
        default=None,
        description="Parsed PBS -l place= directive",
    )
    resource_req: Optional[ResourceRequirement] = Field(
        default=None,
        description="Parsed LSF -R resource requirement",
    )

    array_index: str = Field(default="", description="Raw array job index range (e.g., '1-100:2')")

    # Structured array spec (Phase 21)
    array_spec: Optional[ArraySpec] = Field(
        default=None,
        description="Parsed array job specification",
    )

    # Script content
    script_body: str = Field(default="", description="Raw script content")

    # Environment
    environment: Dict[str, str] = Field(
        default_factory=dict,
        description="Environment variables to set",
    )

    # Detected environment variables
    detected_vars: Optional[List[DetectedVar]] = Field(
        default=None,
        description="Detected scheduler-specific env vars in script",
    )

    # Extensions and directives
    extensions: Dict[str, Any] = Field(
        default_factory=dict,
        description="Scheduler-specific fields",
    )
    directives: List[Directive] = Field(
        default_factory=list,
        description="Source provenance for parsed directives",
    )

    model_config = {
        "extra": "ignore",  # Ignore unknown fields from Go JSON
    }

    # Backward-compatible convenience properties for flat resource access
    @property
    def node_count(self) -> int:
        """Number of nodes requested (delegates to resources.node_count)."""
        return self.resources.node_count

    @property
    def cpu_count(self) -> int:
        """Number of CPUs (delegates to resources.cpu_count)."""
        return self.resources.cpu_count

    @property
    def gpu_count(self) -> int:
        """Number of GPUs requested (delegates to resources.gpu_count)."""
        return self.resources.gpu_count

    @property
    def gpu_type(self) -> str:
        """GPU type requested (delegates to resources.gpu_type)."""
        return self.resources.gpu_type

    @property
    def memory(self) -> str:
        """Memory request (delegates to resources.memory)."""
        return self.resources.memory

    @property
    def walltime(self) -> int:
        """Wall time in nanoseconds (delegates to resources.walltime)."""
        return self.resources.walltime

    @property
    def walltime_timedelta(self) -> timedelta:
        """Convert walltime from nanoseconds to timedelta."""
        return self.resources.walltime_timedelta


class DetectionResult(BaseModel):
    """Scheduler detection result.

    Matches Go: parser.DetectionResult in detection.go

    Attributes:
        scheduler: Detected scheduler name (e.g., "slurm", "pbs", "unknown")
        confidence: Detection confidence score (0.0-1.0)
        reasons: Why this scheduler was detected
    """

    scheduler: str = Field(description="Detected scheduler name")
    confidence: float = Field(
        ge=0.0,
        le=1.0,
        description="Detection confidence (0.0-1.0)",
    )
    reasons: List[str] = Field(
        default_factory=list,
        description="Why this scheduler was detected",
    )


class ValidationErrorDetail(BaseModel):
    """Single validation error.

    Matches Go: hpcerrors.ValidationError in errors.go

    Attributes:
        line: Line number where error occurred (0 if unknown)
        field: Field that failed validation
        message: Error description
        value: Invalid value that was provided
    """

    line: int = Field(
        default=0,
        ge=0,
        description="Line number (0 if unknown)",
    )
    field: str = Field(description="Field that failed validation")
    message: str = Field(description="Error description")
    value: str = Field(description="Invalid value")


class ValidationResult(BaseModel):
    """Validation result from validate command.

    Attributes:
        valid: Whether the script is valid
        errors: List of validation errors if any
    """

    valid: bool = Field(description="Whether the script is valid")
    errors: List[ValidationErrorDetail] = Field(
        default_factory=list,
        description="Validation errors if any",
    )


class SourceLoc(BaseModel):
    """Source location within a script file.

    Matches Go: ir.SourceLoc in source_loc.go

    Attributes:
        line: Line number (1-based, 0 if unknown)
        column: Column offset (0-based, 0 if unknown)
        end_line: End line number (0 if unknown)
        end_column: End column offset (0 if unknown)
        byte_offset: Byte offset from start of file (0 if unknown)
    """

    line: int = Field(default=0, ge=0, description="Line number (1-based, 0 if unknown)")
    column: int = Field(default=0, ge=0, description="Column offset (0-based)")
    end_line: int = Field(default=0, ge=0, description="End line number")
    end_column: int = Field(default=0, ge=0, description="End column offset")
    byte_offset: int = Field(default=0, ge=0, description="Byte offset from start of file")

    model_config = {"extra": "ignore"}


class ParseDiagnostic(BaseModel):
    """A single diagnostic message from parsing.

    Matches Go: ir.ParseDiagnostic in diagnostics.go
    Severity levels: 0=error, 1=warning, 2=info (zero-value = most serious).

    Attributes:
        severity: Severity level (0=error, 1=warning, 2=info)
        location: Source location of the diagnostic
        field: Field name related to the diagnostic
        raw_value: The raw value that caused the diagnostic
        message: Human-readable diagnostic message
        suggestion: Suggested fix (if available)
    """

    severity: int = Field(default=0, ge=0, le=2, description="Severity (0=error, 1=warning, 2=info)")
    location: SourceLoc = Field(default_factory=SourceLoc, description="Source location")
    field: str = Field(default="", description="Related field name")
    raw_value: str = Field(default="", description="Raw value that caused the diagnostic")
    message: str = Field(default="", description="Human-readable message")
    suggestion: str = Field(default="", description="Suggested fix")

    model_config = {"extra": "ignore"}

    @property
    def is_error(self) -> bool:
        """True if this diagnostic is an error (severity 0)."""
        return self.severity == 0

    @property
    def is_warning(self) -> bool:
        """True if this diagnostic is a warning (severity 1)."""
        return self.severity == 1

    @property
    def is_info(self) -> bool:
        """True if this diagnostic is informational (severity 2)."""
        return self.severity == 2

    @property
    def severity_name(self) -> str:
        """Human-readable severity name."""
        return {0: "error", 1: "warning", 2: "info"}.get(self.severity, "unknown")


class ParseCoverage(BaseModel):
    """Field coverage report from parsing.

    Matches Go: ir.ParseCoverage in coverage.go
    Field status values: 0=success, 1=default, 2=failed

    Attributes:
        fields: Map of field name to coverage status (0=success, 1=default, 2=failed)
    """

    fields: Dict[str, int] = Field(default_factory=dict, description="Field coverage status map")

    model_config = {"extra": "ignore"}


class ParseResult(BaseModel):
    """Detailed parse result with diagnostics and coverage.

    Matches Go: ir.ParseResult in parse_result.go
    Returned by parse_detailed() for full diagnostic information.

    Attributes:
        spec: Parsed job specification (None if parsing failed completely)
        diagnostics: List of diagnostic messages (errors, warnings, info)
        coverage: Field coverage report (None if not tracked)
        field_origin: Map of field names to their source locations (None if not tracked)
    """

    spec: Optional[JobSpec] = Field(default=None, description="Parsed job specification")
    diagnostics: List[ParseDiagnostic] = Field(default_factory=list, description="Diagnostic messages")
    coverage: Optional[ParseCoverage] = Field(default=None, description="Field coverage report")
    field_origin: Optional[Dict[str, SourceLoc]] = Field(default=None, description="Field source locations")

    model_config = {"extra": "ignore"}

    @property
    def errors(self) -> List[ParseDiagnostic]:
        """All error-level diagnostics."""
        return [d for d in self.diagnostics if d.is_error]

    @property
    def warnings(self) -> List[ParseDiagnostic]:
        """All warning-level diagnostics."""
        return [d for d in self.diagnostics if d.is_warning]

    @property
    def info(self) -> List[ParseDiagnostic]:
        """All info-level diagnostics."""
        return [d for d in self.diagnostics if d.is_info]

    @property
    def has_errors(self) -> bool:
        """True if any error-level diagnostics exist."""
        return any(d.is_error for d in self.diagnostics)
