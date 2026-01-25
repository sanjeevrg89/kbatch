# Cloud Providers Quick Start

## Overview

Quantum now supports 7 cloud providers for GPU workloads:

**Hyperscalers (Spot Pricing):**
- AWS Spot
- GCP Preemptible
- Azure Spot
- Oracle Cloud Spot (NEW)

**Neo-Clouds (On-Demand):**
- Lambda Labs
- CoreWeave (NEW)
- Crusoe Cloud (NEW)

---

## Quick Setup

### 1. Set Environment Variables

```bash
# Oracle Cloud
export ORACLE_COMPARTMENT_ID="ocid1.compartment.oc1..xxx"

# CoreWeave
export COREWEAVE_API_TOKEN="your-kubernetes-token"
export COREWEAVE_NAMESPACE="your-namespace"  # optional

# Crusoe Cloud
export CRUSOE_API_KEY="crusoe_xxx"
export CRUSOE_PROJECT_ID="proj-xxx"
```

### 2. Compare Prices Across All Providers

```bash
# Build the CLI
cd /Users/sganjiha/quantumhpc
go build -o cloud-compare ./cmd/cloud-compare

# Compare H100 GPU prices
./cloud-compare H100 8 24

# Compare A100 GPU prices
./cloud-compare A100 4 12
```

### 3. Example Output

```
=== Multi-Cloud GPU Pricing Comparison ===
GPU Type: H100 x8
Duration: 24.0 hours

Querying all cloud providers...
✓ Found best cloud in 234ms

╔════════════════════════════════════════════════════════════╗
║  RECOMMENDED: Oracle Cloud                                 ║
╠════════════════════════════════════════════════════════════╣
║  Region:          us-ashburn-1                              ║
║  Instance Type:   BM.GPU.H100.8                             ║
║  Price/Hour:      $19.20                                    ║
║  Total Cost:      $460.80                                   ║
║  Spot Instance:   Yes                                       ║
║  Interruption:    5.0%                                      ║
╚════════════════════════════════════════════════════════════╝

=== Detailed Provider Comparison ===

PROVIDER             INSTANCE TYPE        PRICE/HR        TOTAL       SCORE   STATUS
---------------------------------------------------------------------------------------------------
Oracle Cloud         BM.GPU.H100.8        $19.20          $460.80     3.84    ✓ Available
Lambda Labs          gpu_8x_h100_pcie     $19.92          $478.08     3.98    ✓ Available
CoreWeave            8xH100_NVLINK        $21.52          $516.48     4.30    ✓ Available
Crusoe Cloud         h100.8x              $25.60          $614.40     5.12    ✓ Available
AWS                  p5.48xlarge          $24.00          $576.00     4.80    ✓ Available
```

---

## Pricing Reference

### H100 GPUs (8x, 24 hours)
| Provider | Type | $/hr | Total | Savings |
|----------|------|------|-------|---------|
| Oracle | Spot | $19.20 | $460.80 | Best |
| Lambda | On-Demand | $19.92 | $478.08 | 4% more |
| CoreWeave | On-Demand | $21.52 | $516.48 | 12% more |
| AWS | Spot | $24.00 | $576.00 | 25% more |
| Crusoe | On-Demand | $25.60 | $614.40 | 33% more |

### A100 GPUs (8x, 24 hours)
| Provider | Type | $/hr | Total | Savings |
|----------|------|------|-------|---------|
| Lambda | On-Demand | $10.32 | $247.68 | Best |
| Oracle | Spot | $12.00 | $288.00 | 16% more |
| AWS | Spot | $12.00 | $288.00 | 16% more |
| CoreWeave | On-Demand | $17.68 | $424.32 | 71% more |
| Crusoe | On-Demand | $23.12 | $554.88 | 124% more |

---

## Provider Highlights

### Oracle Cloud
- **Best For:** Large H100/A100 workloads with spot pricing
- **Advantage:** 50% discount on spot instances
- **Limitation:** ~5% interruption rate

### CoreWeave
- **Best For:** Multi-node distributed training (NVLink)
- **Advantage:** High-bandwidth networking, K8s native
- **Limitation:** No spot pricing

### Crusoe Cloud
- **Best For:** Cost-conscious, sustainable energy focus
- **Advantage:** Per-second billing, competitive pricing
- **Limitation:** Fewer regions than hyperscalers

---

## Testing

All providers have unit tests:

```bash
# Test Oracle
go test -v ./pkg/cloud/oracle/...

# Test CoreWeave
go test -v ./pkg/cloud/coreweave/...

# Test Crusoe
go test -v ./pkg/cloud/crusoe/...

# Test all
go test -v ./pkg/cloud/...
```

---

## Production Integration

**Current Status:** Mock implementations with fixed pricing

**To Enable Real API Calls:**

1. **Oracle:** Add `github.com/oracle/oci-go-sdk/v65/core`
2. **CoreWeave:** Add `k8s.io/client-go`
3. **Crusoe:** Already using `net/http` (just need real endpoints)

Estimated time: 5-7 days for full integration

---

## Documentation

Full details: `/Users/sganjiha/quantumhpc/CLOUD-PROVIDERS-IMPLEMENTATION.md`

Questions? See project CLAUDE.md for architecture details.
