"""
Custom exceptions for QuantumHPC SDK.
"""


class QuantumAPIError(Exception):
    """Base exception for all QuantumHPC API errors."""

    def __init__(
        self,
        message: str,
        status_code: int = None,
        response: dict = None,
    ):
        """
        Initialize API error.

        Args:
            message: Error message
            status_code: HTTP status code
            response: Full API response dict
        """
        self.message = message
        self.status_code = status_code
        self.response = response or {}
        super().__init__(self.message)

    def __str__(self) -> str:
        if self.status_code:
            return f"[{self.status_code}] {self.message}"
        return self.message


class AuthenticationError(QuantumAPIError):
    """Raised when API authentication fails."""

    def __init__(self, message: str = "Authentication failed"):
        super().__init__(message, status_code=401)


class AuthorizationError(QuantumAPIError):
    """Raised when user lacks permission for an operation."""

    def __init__(self, message: str = "Insufficient permissions"):
        super().__init__(message, status_code=403)


class JobNotFoundError(QuantumAPIError):
    """Raised when a requested job does not exist."""

    def __init__(self, job_id: str):
        super().__init__(f"Job not found: {job_id}", status_code=404)
        self.job_id = job_id


class ResourceNotFoundError(QuantumAPIError):
    """Raised when a requested resource does not exist."""

    def __init__(self, resource_type: str, resource_id: str):
        super().__init__(
            f"{resource_type} not found: {resource_id}",
            status_code=404,
        )
        self.resource_type = resource_type
        self.resource_id = resource_id


class RateLimitError(QuantumAPIError):
    """Raised when API rate limit is exceeded."""

    def __init__(
        self,
        message: str = "Rate limit exceeded",
        retry_after: int = None,
    ):
        super().__init__(message, status_code=429)
        self.retry_after = retry_after  # Seconds to wait


class ValidationError(QuantumAPIError):
    """Raised when request validation fails."""

    def __init__(self, message: str, field: str = None):
        super().__init__(message, status_code=400)
        self.field = field


class ServerError(QuantumAPIError):
    """Raised when server returns 5xx error."""

    def __init__(self, message: str = "Server error", status_code: int = 500):
        super().__init__(message, status_code=status_code)


class NetworkError(QuantumAPIError):
    """Raised when network request fails."""

    def __init__(self, message: str, original_error: Exception = None):
        super().__init__(message)
        self.original_error = original_error


class TimeoutError(QuantumAPIError):
    """Raised when request times out."""

    def __init__(self, message: str = "Request timed out"):
        super().__init__(message)


class InvalidAPIKeyError(AuthenticationError):
    """Raised when API key is invalid or malformed."""

    def __init__(self):
        super().__init__(
            "Invalid API key. API keys must start with 'qhpc_'"
        )


class QuotaExceededError(QuantumAPIError):
    """Raised when account quota is exceeded."""

    def __init__(self, resource: str, limit: int):
        super().__init__(
            f"Quota exceeded for {resource}: limit is {limit}",
            status_code=429,
        )
        self.resource = resource
        self.limit = limit


class JobFailedError(QuantumAPIError):
    """Raised when a job fails during execution."""

    def __init__(self, job_id: str, reason: str = None, exit_code: int = None):
        message = f"Job {job_id} failed"
        if reason:
            message += f": {reason}"
        if exit_code is not None:
            message += f" (exit code: {exit_code})"

        super().__init__(message)
        self.job_id = job_id
        self.reason = reason
        self.exit_code = exit_code


class InsufficientResourcesError(QuantumAPIError):
    """Raised when requested resources are not available."""

    def __init__(self, message: str = "Insufficient resources"):
        super().__init__(message, status_code=503)
