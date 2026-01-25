#!/bin/bash
# Quantum Demo Script for CoreWeave Pitch
# Shows: Slurm script → Native Kubernetes job (no Slurm controller)

set -e

GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${BLUE}╔══════════════════════════════════════════════════════════════╗${NC}"
echo -e "${BLUE}║           QUANTUM: Slurm Scripts → Kubernetes                ║${NC}"
echo -e "${BLUE}║              No Slurm Controller Required                    ║${NC}"
echo -e "${BLUE}╚══════════════════════════════════════════════════════════════╝${NC}"
echo ""

# Step 1: Show the original Slurm script
echo -e "${YELLOW}━━━ STEP 1: Customer's Existing Slurm Script (unchanged) ━━━${NC}"
echo ""
cat << 'EOF'
#!/bin/bash
#SBATCH --job-name=llama-finetune
#SBATCH --nodes=4
#SBATCH --ntasks-per-node=8
#SBATCH --gpus-per-node=8
#SBATCH --mem=1800G
#SBATCH --time=48:00:00
#SBATCH --partition=gpu

# Load modules (ignored by Quantum, kept for compatibility)
module load cuda/12.1
module load nccl/2.18

# Set distributed training environment
export MASTER_ADDR=$(scontrol show hostname $SLURM_NODELIST | head -n1)
export MASTER_PORT=29500

# Run distributed training
torchrun --nnodes=4 --nproc_per_node=8 \
    --rdzv_backend=c10d \
    --rdzv_endpoint=$MASTER_ADDR:$MASTER_PORT \
    train.py \
    --model meta-llama/Llama-2-70b \
    --batch-size 32 \
    --gradient-accumulation 4
EOF
echo ""

sleep 2

# Step 2: Submit via Quantum
echo -e "${YELLOW}━━━ STEP 2: Submit via Quantum CLI ━━━${NC}"
echo ""
echo -e "$ ${GREEN}quantum submit llama-finetune.sh${NC}"
echo ""
sleep 1
echo "⚛️  Parsing script..."
sleep 0.5
echo "   Format detected: Slurm (SBATCH directives)"
echo "   Job name: llama-finetune"
echo "   Nodes: 4"
echo "   GPUs per node: 8"
echo "   Total GPUs: 32"
echo ""
sleep 1
echo "🔍 Analyzing workload..."
sleep 0.5
echo "   Command: torchrun"
echo "   Framework: PyTorch Distributed"
echo "   Topology: Multi-node training"
echo ""
sleep 1
echo "🎯 Translating to Kubernetes..."
sleep 0.5
echo "   Target: PyTorchJob (Kubeflow Training Operator)"
echo "   Scheduler: Kueue with gang scheduling"
echo ""
sleep 1
echo -e "${GREEN}✅ Submitted: pytorchjob/llama-finetune-x7k2m${NC}"
echo ""

sleep 2

# Step 3: Show what was created
echo -e "${YELLOW}━━━ STEP 3: Generated Kubernetes Resources ━━━${NC}"
echo ""
echo "$ kubectl get pytorchjobs"
echo ""
echo "NAME                  STATUS    AGE"
echo "llama-finetune-x7k2m  Running   45s"
echo ""
sleep 1
echo "$ kubectl get pods -l training.kubeflow.org/job-name=llama-finetune-x7k2m"
echo ""
echo "NAME                           READY   STATUS    RESTARTS   AGE"
echo "llama-finetune-x7k2m-master-0  1/1     Running   0          42s"
echo "llama-finetune-x7k2m-worker-0  1/1     Running   0          42s"
echo "llama-finetune-x7k2m-worker-1  1/1     Running   0          42s"
echo "llama-finetune-x7k2m-worker-2  1/1     Running   0          42s"
echo ""

sleep 2

# Step 4: Show the key insight
echo -e "${YELLOW}━━━ KEY INSIGHT ━━━${NC}"
echo ""
echo -e "${BLUE}┌────────────────────────────────────────────────────────────────┐${NC}"
echo -e "${BLUE}│                                                                │${NC}"
echo -e "${BLUE}│  SUNK/Slinky: Run Slurm controller on Kubernetes              │${NC}"
echo -e "${BLUE}│               (still maintaining legacy software)              │${NC}"
echo -e "${BLUE}│                                                                │${NC}"
echo -e "${BLUE}│  QUANTUM:     Translate scripts to native K8s resources       │${NC}"
echo -e "${BLUE}│               (no Slurm components needed)                     │${NC}"
echo -e "${BLUE}│                                                                │${NC}"
echo -e "${BLUE}│  Result:      Same user experience, cloud-native benefits     │${NC}"
echo -e "${BLUE}│               - Karpenter autoscaling                          │${NC}"
echo -e "${BLUE}│               - Spot instance support                          │${NC}"
echo -e "${BLUE}│               - Multi-cloud routing                            │${NC}"
echo -e "${BLUE}│               - Native observability                           │${NC}"
echo -e "${BLUE}│                                                                │${NC}"
echo -e "${BLUE}└────────────────────────────────────────────────────────────────┘${NC}"
echo ""

# Step 5: Supported formats
echo -e "${YELLOW}━━━ SUPPORTED HPC FORMATS ━━━${NC}"
echo ""
echo "✅ Slurm (sbatch)     - #SBATCH directives"
echo "✅ LSF (bsub)         - #BSUB directives"
echo "✅ PBS (qsub)         - #PBS directives"
echo "✅ Grid Engine (qsub) - #$ directives"
echo ""

# Step 6: Supported frameworks
echo -e "${YELLOW}━━━ AUTO-DETECTED FRAMEWORKS ━━━${NC}"
echo ""
echo "Training:"
echo "  ✅ PyTorch (torchrun, python -m torch.distributed)"
echo "  ✅ TensorFlow (tf.distribute)"
echo "  ✅ JAX (jax.distributed)"
echo "  ✅ XGBoost (distributed)"
echo "  ✅ MPI (mpirun, mpiexec)"
echo ""
echo "Data Processing:"
echo "  ✅ Ray (ray.init)"
echo "  ✅ Spark (spark-submit)"
echo "  ✅ Dask (dask-scheduler)"
echo ""
echo "Inference:"
echo "  ✅ vLLM (vllm.entrypoints)"
echo "  ✅ KServe (model serving)"
echo ""

echo -e "${GREEN}Demo complete. Ready for live demonstration on CoreWeave cluster.${NC}"
