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

    @field_validator("dependencies", mode="before")
    @classmethod
    def _validate_dependencies(cls, v):
        """Handle null from Go JSON by converting to empty list."""
        if v is None:
            return []
        return v

    constraints: str = Field(default="", description="Constraint expressions")
    array_index: str = Field(default="", description="Raw array job index range (e.g., '1-100:2')")

    # Script content
    script_body: str = Field(default="", description="Raw script content")

    # Environment
    environment: Dict[str, str] = Field(
        default_factory=dict,
        description="Environment variables to set",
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
