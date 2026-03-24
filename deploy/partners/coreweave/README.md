# CoreWeave Integration

## Overview

QuantumHPC Translator enables CoreWeave customers to run existing HPC
workloads on CoreWeave's Kubernetes infrastructure with zero YAML required.

## Quick Start

1. Deploy the translator:
   ```bash
   kubectl apply -f deploy/kubernetes/
   ```

2. Configure partner settings:
   ```bash
   kubectl create secret generic quantum-partner-config \
     --from-file=config.yaml=deploy/partners/coreweave/config.yaml
   ```

3. Submit a Slurm job:
   ```bash
   quantum translate my-job.sh | kubectl apply -f -
   ```

## CoreWeave-Specific Features

- Automatic GPU scheduling with A100/H100 selectors
- Native support for CoreWeave's high-speed networking
- Integration with CoreWeave's object storage

## Support

Contact CoreWeave support for enterprise integration assistance.
