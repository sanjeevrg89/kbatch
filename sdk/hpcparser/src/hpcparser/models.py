"""Pydantic V2 models matching Go IR types exactly.

These models deserialize JSON output from the hpcparser Go binary.
Field names use aliases to match Go's camelCase JSON keys.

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


class JobSpec(BaseModel):
    """Scheduler-agnostic job specification.

    Matches Go: ir.JobSpec in types.go with embedded Resources.
    Go embeds Resources struct, so all resource fields are flat here.

    Note: Walltime is stored as nanoseconds (Go time.Duration JSON encoding).
    Use the walltime_timedelta property for a human-readable timedelta.

    Attributes:
        node_count: Number of nodes requested
        cpu_count: Number of CPUs (per node or total, scheduler-dependent)
        gpu_count: Number of GPUs requested
        gpu_type: GPU type requested (e.g., 'a100', 'v100')
        memory: Memory request in raw format (e.g., "4G", "4096M")
        walltime: Wall time limit in nanoseconds (Go time.Duration)
        job_name: Name of the job
        output_file: Path to standard output file
        error_file: Path to standard error file
        working_directory: Directory where job will execute
        queue: Queue/partition name
        account: Account to charge for resources
        qos: Quality of Service level
        dependencies: List of job IDs that must complete first
        mail_type: When to send email notifications
        mail_user: Email address for notifications
        environment: Environment variables to set
        array_index: Raw array job index range
        array_step: Step value for array jobs
        script_body: Raw script content
        constraints: Constraint expressions
        source_scheduler: Which scheduler produced this JobSpec
        extensions: Scheduler-specific fields
        directives: Source provenance for parsed directives
        detected_scheduler: Auto-detected scheduler type
        confidence_score: Detection confidence (0.0-1.0)
        detection_reasons: Why this scheduler was detected
    """

    # Resources (from embedded Resources struct in Go)
    node_count: int = Field(
        default=0,
        alias="nodeCount",
        ge=0,
        description="Number of nodes requested",
    )
    cpu_count: int = Field(
        default=0,
        alias="cpuCount",
        ge=0,
        description="Number of CPUs",
    )
    gpu_count: int = Field(
        default=0,
        alias="gpuCount",
        ge=0,
        description="Number of GPUs requested",
    )
    gpu_type: str = Field(
        default="",
        alias="gpuType",
        description="GPU type requested (e.g., 'a100', 'v100', 'h100')",
    )
    memory: str = Field(
        default="",
        description="Memory request in raw format (e.g., '4G', '4096M')",
    )
    walltime: int = Field(
        default=0,
        ge=0,
        description="Wall time limit in nanoseconds (Go time.Duration)",
    )

    # Job identity
    job_name: str = Field(
        default="",
        alias="jobName",
        description="Name of the job",
    )
    output_file: str = Field(
        default="",
        alias="outputFile",
        description="Path to standard output file",
    )
    error_file: str = Field(
        default="",
        alias="errorFile",
        description="Path to standard error file",
    )
    working_directory: str = Field(
        default="",
        alias="workingDirectory",
        description="Directory where job will execute",
    )

    # Scheduling
    queue: str = Field(default="", description="Queue/partition name")
    account: str = Field(default="", description="Account to charge")
    qos: str = Field(default="", description="Quality of Service level")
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

    # Notifications
    mail_type: str = Field(
        default="",
        alias="mailType",
        description="When to send email (e.g., 'BEGIN,END,FAIL')",
    )
    mail_user: str = Field(
        default="",
        alias="mailUser",
        description="Email address for notifications",
    )

    # Environment
    environment: Dict[str, str] = Field(
        default_factory=dict,
        description="Environment variables to set",
    )

    # Array jobs
    array_index: str = Field(
        default="",
        alias="arrayIndex",
        description="Raw array job index range (e.g., '1-100:2')",
    )
    array_step: int = Field(
        default=0,
        alias="arrayStep",
        ge=0,
        description="Step value for array jobs",
    )

    # Script content
    script_body: str = Field(
        default="",
        alias="scriptBody",
        description="Raw script content",
    )
    constraints: str = Field(
        default="",
        description="Constraint expressions",
    )

    # Source tracking
    source_scheduler: str = Field(
        default="",
        alias="sourceScheduler",
        description="Which scheduler produced this JobSpec",
    )
    extensions: Dict[str, Any] = Field(
        default_factory=dict,
        description="Scheduler-specific fields",
    )
    directives: List[Directive] = Field(
        default_factory=list,
        description="Source provenance for parsed directives",
    )

    # Detection metadata
    detected_scheduler: str = Field(
        default="",
        alias="detectedScheduler",
        description="Auto-detected scheduler type",
    )
    confidence_score: float = Field(
        default=0.0,
        alias="confidenceScore",
        ge=0.0,
        le=1.0,
        description="Detection confidence (0.0-1.0)",
    )
    detection_reasons: List[str] = Field(
        default_factory=list,
        alias="detectionReasons",
        description="Why this scheduler was detected",
    )

    model_config = {
        "populate_by_name": True,  # Allow both field names and aliases
        "extra": "ignore",  # Ignore unknown fields from Go JSON
    }

    @property
    def walltime_timedelta(self) -> timedelta:
        """Convert walltime from nanoseconds to timedelta.

        Go's time.Duration serializes to nanoseconds (int64).
        This property provides a human-readable representation.

        Returns:
            timedelta representation of walltime
        """
        return timedelta(microseconds=self.walltime / 1000)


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
