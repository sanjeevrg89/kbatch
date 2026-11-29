# Installation

## Homebrew (macOS and Linux)

```bash
brew install kbatch
```

Verify:

```bash
kbatch --version
```

## Go Install

Requires Go 1.25 or later.

```bash
go install github.com/sanjeevrg89/kbatch/cmd/kbatch@latest
```

The binary installs to `$GOPATH/bin/kbatch`. Ensure `$GOPATH/bin` is in your `PATH`.

Verify:

```bash
kbatch --version
```

## From Source

```bash
git clone https://github.com/sanjeevrg89/kbatch.git
cd quantumhpc
make build
```

The binary is at `bin/kbatch`. To install to `$GOPATH/bin`:

```bash
make install
```

Verify:

```bash
./bin/kbatch --version
```

## Docker

```bash
docker run --rm -v "$(pwd)":/work ghcr.io/lifeiscrazy/kbatch:latest parse /work/job.sh
```

Generate a K8s manifest:

```bash
docker run --rm -v "$(pwd)":/work ghcr.io/lifeiscrazy/kbatch:latest k8s /work/job.sh
```

Verify:

```bash
docker run --rm ghcr.io/lifeiscrazy/kbatch:latest --version
```

## Python SDK

The Python SDK wraps the Go binary for use in Python workflows.

```bash
pip install hpcparser
```

Usage:

```python
from hpcparser import parse, detect

result = parse("job.sh")
print(result.job_name)
print(result.resources.gpu_count)

scheduler = detect("job.sh")
print(scheduler.name)       # "slurm"
print(scheduler.confidence) # 0.95
```

Verify:

```bash
python -c "import hpcparser; print(hpcparser.__version__)"
```

## Shell Completions

Generate completions for your shell:

```bash
# Bash
source <(kbatch completion bash)

# Zsh
source <(kbatch completion zsh)

# Fish
kbatch completion fish | source
```

To install permanently:

```bash
# Bash (Linux)
kbatch completion bash > /etc/bash_completion.d/kbatch

# Bash (macOS via Homebrew)
kbatch completion bash > $(brew --prefix)/etc/bash_completion.d/kbatch

# Zsh
kbatch completion zsh > "${fpath[1]}/_kbatch"

# Fish
kbatch completion fish > ~/.config/fish/completions/kbatch.fish
```

## Verifying Your Installation

Run these commands to confirm everything works:

```bash
kbatch --version            # Print version
kbatch detect job.sh        # Auto-detect scheduler type
kbatch parse job.sh         # Parse to JSON
kbatch k8s job.sh           # Generate K8s manifest
```
