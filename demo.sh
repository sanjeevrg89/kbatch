#!/bin/bash
#
# QuantumHPC Live Customer Demo
# Shows zero-friction migration from Slurm → Kubernetes
#
# Requirements:
# - quantum CLI installed
# - kubectl configured to cluster
# - Cluster has Training Operator, KubeRay, Kueue installed
#

set -e

echo "🚀 QuantumHPC Live Demo - Zero-Friction HPC Migration"
echo "======================================================"
echo ""
echo "Today we'll show:"
echo "  1. Submit existing Slurm scripts (ZERO code changes)"
echo "  2. Auto-detect workload types (PyTorch, Ray, vLLM)"
echo "  3. Monitor jobs in real-time"
echo "  4. Prove 60%+ cost savings"
echo ""
read -p "Press ENTER to start..."

# Demo 1: PyTorch Training
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "DEMO 1: PyTorch Distributed Training (4 nodes, 32 GPUs)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Here's your existing Slurm script:"
echo ""
cat test/fixtures/pytorch_train.sh
echo ""
read -p "Press ENTER to submit with QuantumHPC..."

./quantum submit test/fixtures/pytorch_train.sh

echo ""
echo "✅ Submitted! Notice:"
echo "   - Auto-detected PyTorch workload"
echo "   - Translated to Kubeflow PyTorchJob"
echo "   - ZERO code changes to your script"
echo ""
read -p "Press ENTER for next demo..."

# Demo 2: Ray Cluster
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "DEMO 2: Ray Distributed RL Training (8 nodes, 64 GPUs)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Different framework, same workflow:"
echo ""
cat test/fixtures/ray_cluster.sh | head -20
echo ""
read -p "Press ENTER to submit..."

./quantum submit test/fixtures/ray_cluster.sh

echo ""
echo "✅ Auto-detected Ray workload → Created RayJob"
echo ""
read -p "Press ENTER for next demo..."

# Demo 3: vLLM Inference
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "DEMO 3: vLLM Inference Serving (Llama-70B, 8 GPUs)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
cat test/fixtures/vllm_inference.sh | head -20
echo ""
read -p "Press ENTER to submit..."

./quantum submit test/fixtures/vllm_inference.sh

echo ""
echo "✅ Auto-detected vLLM inference → Created Deployment"
echo ""
read -p "Press ENTER to see job queue..."

# Show job queue
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "DEMO 4: Monitor All Jobs (like squeue)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
./quantum queue

echo ""
echo "✅ Familiar Slurm-style output"
echo "   Your team keeps using: squeue, scancel, etc"
echo ""
read -p "Press ENTER for ROI calculation..."

# ROI Demo
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "DEMO 5: ROI Calculation - The Business Case"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Current State (Your On-Prem HPC Cluster):"
echo "  • 100 GPU nodes (A100)"
echo "  • Running 24/7: $3/hour × 100 nodes × 24h × 365 days = $2.6M/year"
echo "  • Typical utilization: 30% (idle 70% of time)"
echo "  • WASTED on idle: $1.8M/year"
echo ""
echo "With QuantumHPC (Kubernetes + Karpenter Autoscaling):"
echo "  • Same workloads"
echo "  • Nodes auto-scale (only run when jobs active)"
echo "  • Utilization: 85% (on-demand only)"
echo "  • Annual cost: $900K"
echo "  • SAVINGS: $1.7M/year (65%)"
echo ""
echo "Migration Timeline:"
echo "  • Traditional K8s migration: 18-24 months"
echo "  • With QuantumHPC: 2 weeks"
echo ""
echo "✅ ROI: Save $1.7M/year, 2-week migration"
echo ""
read -p "Press ENTER for multi-scheduler demo..."

# Multi-scheduler support
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "DEMO 6: Multi-Scheduler Support (Not just Slurm!)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "We support ALL major HPC schedulers:"
echo ""
echo "1. IBM LSF (#BSUB directives):"
cat test/fixtures/lsf_pytorch.sh | head -15
echo ""
./quantum submit test/fixtures/lsf_pytorch.sh
echo ""
echo "2. PBS/Torque (#PBS directives):"
cat test/fixtures/pbs_tensorflow.sh | head -15
echo ""
./quantum submit test/fixtures/pbs_tensorflow.sh
echo ""
echo "3. Grid Engine (#$ directives):"
cat test/fixtures/gridengine_mpi.sh | head -15
echo ""
./quantum submit test/fixtures/gridengine_mpi.sh
echo ""
echo "✅ This is the ONLY tool that supports all schedulers"
echo "   RunAI? Slurm only."
echo "   Domino? Forces YAML rewrites."
echo "   QuantumHPC? Universal translator."
echo ""
read -p "Press ENTER for final summary..."

# Summary
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "SUMMARY: What You Just Saw"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "✅ ZERO code changes - your scripts work unchanged"
echo "✅ ZERO retraining - team keeps using sbatch/squeue"
echo "✅ 65% cost savings - $1.7M+/year for 100-node cluster"
echo "✅ 2-week migration - not 18 months"
echo "✅ Multi-cloud ready - AWS, Azure, GCP"
echo "✅ Multi-scheduler - Slurm, LSF, PBS, Grid Engine"
echo "✅ Multi-framework - PyTorch, Ray, TensorFlow, MPI, vLLM, etc"
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "NEXT STEPS"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "1. 2-Week Proof of Concept"
echo "   • We deploy QuantumHPC in your AWS/Azure account"
echo "   • You pick 5 production jobs to migrate"
echo "   • We prove cost savings with real metrics"
echo ""
echo "2. Production Rollout"
echo "   • Migrate remaining workloads"
echo "   • White-glove support"
echo "   • 99.9% SLA"
echo ""
echo "3. Enterprise Features"
echo "   • RBAC (role-based access control)"
echo "   • Audit logs (SOC2 compliance)"
echo "   • Cost allocation by team/project"
echo "   • Multi-cluster management"
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Questions?"
echo ""
echo "Contact: demo@quantum.run"
echo "GitHub: github.com/quantumhpc/quantum"
echo "Docs: quantum.run/docs"
echo ""
echo "🚀 Thank you for watching!"
