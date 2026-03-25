# Installation

## Homebrew (macOS and Linux)

```bash
brew install taksha
```

Verify:

```bash
taksha --version
```

## Go Install

Requires Go 1.25 or later.

```bash
go install github.com/lifeiscrazy/quantumhpc/cmd/hpcparser@latest
```

The binary installs to `$GOPATH/bin/taksha`. Ensure `$GOPATH/bin` is in your `PATH`.

Verify:

```bash
taksha --version
```

## From Source

```bash
git clone https://github.com/lifeiscrazy/quantumhpc.git
cd quantumhpc
make build
```

The binary is at `bin/taksha`. To install to `$GOPATH/bin`:

```bash
make install
```

Verify:

```bash
./bin/taksha --version
```

## Docker

```bash
docker run --rm -v "$(pwd)":/work ghcr.io/lifeiscrazy/taksha:latest parse /work/job.sh
```

Generate a K8s manifest:

```bash
docker run --rm -v "$(pwd)":/work ghcr.io/lifeiscrazy/taksha:latest k8s /work/job.sh
```

Verify:

```bash
docker run --rm ghcr.io/lifeiscrazy/taksha:latest --version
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
source <(taksha completion bash)

# Zsh
source <(taksha completion zsh)

# Fish
taksha completion fish | source
```

To install permanently:

```bash
# Bash (Linux)
taksha completion bash > /etc/bash_completion.d/taksha

# Bash (macOS via Homebrew)
taksha completion bash > $(brew --prefix)/etc/bash_completion.d/taksha

# Zsh
taksha completion zsh > "${fpath[1]}/_taksha"

# Fish
taksha completion fish > ~/.config/fish/completions/taksha.fish
```

## Verifying Your Installation

Run these commands to confirm everything works:

```bash
taksha --version            # Print version
taksha detect job.sh        # Auto-detect scheduler type
taksha parse job.sh         # Parse to JSON
taksha k8s job.sh           # Generate K8s manifest
```
