# Security Policy

## Reporting a Vulnerability

If you discover a security vulnerability in kbatch, please report it responsibly.

**Email:** [sanjeevrg7@gmail.com](mailto:sanjeevrg7@gmail.com)
**Subject line:** `SECURITY: [brief description]`

Please include:

- A description of the vulnerability and its potential impact
- Steps to reproduce or a proof-of-concept
- The version(s) of kbatch affected

**Response time:** We will acknowledge your report within 48 hours and provide an initial assessment within 5 business days.

**Important:** Do not open a public GitHub issue for security vulnerabilities. We will coordinate with you on disclosure timing after a fix is available.

## Supported Versions

| Version | Supported          |
|---------|--------------------|
| 1.0.x   | Yes                |
| < 1.0   | No                 |

## Security Model

kbatch is an HPC-to-Kubernetes job translator. Its security boundaries are intentionally narrow:

**What kbatch does:**

- Parses HPC scheduler scripts (Slurm, PBS, HTCondor, LSF, Grid Engine, LoadLeveler) into a structured intermediate representation
- Generates SkyPilot YAML or Kubernetes manifests from parsed output
- Runs entirely locally with no network calls during parsing or translation

**What kbatch does not do:**

- Execute, eval, or run any content from parsed scripts
- Handle cloud credentials or secrets (SkyPilot manages cloud authentication independently)
- Make outbound network requests during any parsing or translation operation
- Store or cache user data between invocations

## Known Security Features

- **Input size bounds:** Scripts are rejected above 10 MB to prevent resource exhaustion
- **No eval/exec:** Parsed script content is never executed; all processing is purely structural
- **Structured error handling:** Malformed input produces typed errors, not panics or undefined behavior
- **Memory safety:** Core parser is written in Go with no use of `unsafe`

## Disclosure Policy

We follow a coordinated disclosure process:

1. Reporter submits vulnerability via email
2. We acknowledge within 48 hours and begin investigation
3. We develop and test a fix in a private branch
4. We assign a CVE identifier if applicable
5. We release the fix and publish a security advisory on GitHub
6. Reporter may publish their findings after the fix is released

We request a maximum **90-day disclosure window** from initial report to public disclosure. If a fix requires more time, we will negotiate an extended timeline with the reporter.

## Contact

- **Maintainer:** Sanjeev Ganjihal ([@sanjeevrg89](https://github.com/sanjeevrg89))
- **Security email:** [sanjeevrg7@gmail.com](mailto:sanjeevrg7@gmail.com)
