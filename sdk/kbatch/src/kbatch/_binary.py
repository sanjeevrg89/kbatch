"""Binary location and platform detection.

Locates the bundled hpcparser Go binary for the current platform.
Uses importlib.resources for wheel/ZIP compatibility.
"""

import platform
import shutil
import sys
from pathlib import Path

# importlib.resources.files() requires Python 3.9+
if sys.version_info >= (3, 9):
    from importlib import resources
else:
    # Fallback for older Python (should not happen with requires-python >= 3.9)
    import importlib_resources as resources


def get_binary_path() -> Path:
    """Locate the bundled hpcparser binary for the current platform.

    The binary is bundled in the wheel at hpcparser/bin/kbatch-{platform}-{arch}.

    Returns:
        Path to the platform-specific hpcparser binary.

    Raises:
        BinaryNotFoundError: If no binary exists for the current platform.

    Example:
        >>> binary = get_binary_path()
        >>> binary.name
        'kbatch-darwin-arm64'
    """
    system = platform.system().lower()
    machine = platform.machine().lower()

    # Map platform combinations to binary names
    # Normalize architecture names
    if machine in ("x86_64", "amd64", "x64"):
        arch = "amd64"
    elif machine in ("aarch64", "arm64", "arm"):
        arch = "arm64"
    else:
        arch = machine

    # Determine binary name based on OS and architecture
    if system == "linux":
        binary_name = f"kbatch-linux-{arch}"
    elif system == "darwin":
        binary_name = f"kbatch-darwin-{arch}"
    elif system == "windows":
        binary_name = f"kbatch-windows-{arch}.exe"
    else:
        from .errors import BinaryNotFoundError
        raise BinaryNotFoundError(
            platform=f"{system}/{machine}",
            searched_paths=[],
        )

    # Try to locate binary using importlib.resources
    # This works for both wheel installs and editable installs
    try:
        # Modern API (Python 3.9+)
        bin_path = resources.files("kbatch.bin") / binary_name

        # as_file() extracts from wheel/zip if needed
        # For editable installs, returns the actual file path
        with resources.as_file(bin_path) as extracted_path:
            if extracted_path.exists():
                return extracted_path
    except (TypeError, AttributeError, FileNotFoundError):
        pass

    # Fallback 1: development/editable install path
    dev_path = Path(__file__).parent / "bin" / binary_name
    if dev_path.exists():
        return dev_path

    # Fallback 2: system PATH lookup (kbatch or hpcparser)
    for candidate in ("kbatch", "hpcparser"):
        found = shutil.which(candidate)
        if found:
            return Path(found)

    # Binary not found
    from .errors import BinaryNotFoundError

    searched = [
        f"kbatch/bin/{binary_name} (wheel)",
        str(dev_path) + " (development)",
        "PATH (kbatch, hpcparser)",
    ]
    raise BinaryNotFoundError(
        platform=f"{system}/{machine}",
        searched_paths=searched,
    )


def get_platform_info() -> dict:
    """Get current platform information for debugging.

    Returns:
        Dict with system, machine, and binary_name keys.
    """
    system = platform.system().lower()
    machine = platform.machine().lower()

    if machine in ("x86_64", "amd64", "x64"):
        arch = "amd64"
    elif machine in ("aarch64", "arm64", "arm"):
        arch = "arm64"
    else:
        arch = machine

    if system == "windows":
        binary_name = f"kbatch-windows-{arch}.exe"
    else:
        binary_name = f"kbatch-{system}-{arch}"

    return {
        "system": system,
        "machine": machine,
        "arch": arch,
        "binary_name": binary_name,
    }
