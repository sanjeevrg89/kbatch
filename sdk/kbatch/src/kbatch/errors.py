"""Python exceptions matching Go error types.

These exceptions provide structured error information from the Go parser.

Reference:
- pkg/hpcparser/errors/errors.go (ParseError, ValidationError, ErrorList)
- pkg/hpcparser/parser/detection.go (DetectionError concept)
"""

from typing import List, Optional

from .models import ValidationErrorDetail


class HPCParserError(Exception):
    """Base exception for all hpcparser errors."""

    pass


class ParseError(HPCParserError):
    """Error during parsing.

    Matches Go: hpcerrors.ParseError in errors.go

    Attributes:
        line: Line number where error occurred (None if unknown)
        field: Field being parsed (None if unknown)
        raw: Original text that caused the error
    """

    def __init__(
        self,
        message: str,
        *,
        line: Optional[int] = None,
        field: Optional[str] = None,
        raw: Optional[str] = None,
    ):
        self.line = line
        self.field = field
        self.raw = raw
        super().__init__(message)

    def __str__(self) -> str:
        """Format error with context.

        Format matches Go: "line X: field: message"
        """
        parts = []
        if self.line is not None and self.line > 0:
            parts.append(f"line {self.line}")
        if self.field:
            parts.append(self.field)
        if parts:
            return f"{': '.join(parts)}: {self.args[0]}"
        return self.args[0]


class DetectionError(HPCParserError):
    """Error during scheduler detection.

    Raised when detection confidence is too low (< 0.3).
    Matches Go concept: parser.DetectionError (confidence threshold check)

    Attributes:
        confidence: The confidence score that was too low
    """

    def __init__(self, message: str, *, confidence: float = 0.0):
        self.confidence = confidence
        super().__init__(message)

    def __str__(self) -> str:
        return f"{self.args[0]} (confidence: {self.confidence:.2f})"


class ValidationError(HPCParserError):
    """Validation failed with one or more errors.

    Matches Go: hpcerrors.ErrorList with validation errors

    Attributes:
        errors: List of validation error details
    """

    def __init__(self, errors: List[ValidationErrorDetail]):
        self.errors = errors
        error_strs = [
            f"line {e.line}: {e.field}: {e.message}" if e.line > 0
            else f"{e.field}: {e.message}"
            for e in errors
        ]
        super().__init__(f"Validation failed: {'; '.join(error_strs)}")


class BinaryNotFoundError(HPCParserError):
    """Bundled binary not found for current platform.

    Raised when the hpcparser Go binary cannot be located.
    """

    def __init__(self, platform: str, searched_paths: List[str]):
        self.platform = platform
        self.searched_paths = searched_paths
        message = (
            f"hpcparser binary not found for platform: {platform}\n"
            f"Searched paths:\n" + "\n".join(f"  - {p}" for p in searched_paths)
        )
        super().__init__(message)


class TimeoutError(HPCParserError):
    """Binary execution timed out.

    Raised when the Go binary takes too long to respond.

    Attributes:
        timeout_seconds: The timeout duration that was exceeded
    """

    def __init__(self, timeout_seconds: int):
        self.timeout_seconds = timeout_seconds
        super().__init__(f"Binary execution timed out after {timeout_seconds}s")


class SubprocessError(HPCParserError):
    """Error from subprocess execution.

    Raised when the Go binary exits with a non-zero status.

    Attributes:
        return_code: The exit code from the subprocess
        stderr: Standard error output from the subprocess
    """

    def __init__(self, return_code: int, stderr: str):
        self.return_code = return_code
        self.stderr = stderr
        message = f"Binary exited with code {return_code}"
        if stderr.strip():
            message += f": {stderr.strip()}"
        super().__init__(message)
