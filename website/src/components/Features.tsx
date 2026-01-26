import {
  CommandLineIcon,
  CpuChipIcon,
  CloudIcon,
  ArrowPathRoundedSquareIcon,
  CubeTransparentIcon,
  BoltIcon,
  ServerStackIcon,
  ShieldCheckIcon,
} from '@heroicons/react/24/outline';

const features = [
  {
    name: 'Zero Migration',
    description: 'Your existing Slurm, LSF, PBS, and Grid Engine scripts work unchanged. No YAML rewrites, no learning curve.',
    icon: CommandLineIcon,
    code: '# Works as-is\n#SBATCH --gpus=8\npython train.py',
  },
  {
    name: 'Auto-Detection',
    description: 'Automatically detects PyTorch, TensorFlow, Ray, MPI, Spark, Dask workload types from your script.',
    icon: CubeTransparentIcon,
    code: '⚛️ Detected: torchrun\n→ PyTorchJob\n→ 4 workers',
  },
  {
    name: 'Multi-Cloud Ready',
    description: 'Production-ready Terraform for AWS EKS, Azure AKS, and GCP GKE with GPU node groups and autoscaling.',
    icon: CloudIcon,
    code: 'cd infrastructure/aws\nterraform apply\n# Also: azure, gcp',
  },
  {
    name: 'Smart Scheduling',
    description: 'Kueue + Volcano meta-scheduler with gang scheduling, priority preemption, and automatic backend routing.',
    icon: BoltIcon,
    code: '🎯 Backend: Kueue/Volcano\n✓ Gang scheduling\n✓ Auto-routing',
  },
  {
    name: 'Framework Translators',
    description: 'Translates to PyTorchJob, TFJob, RayJob, MPIJob, SparkApplication, DaskJob - native Kubernetes operators.',
    icon: ArrowPathRoundedSquareIcon,
    code: 'Slurm → PyTorchJob\nLSF → MPIJob\nPBS → RayJob',
  },
  {
    name: 'GPU Workloads',
    description: 'Request NVIDIA GPUs (H100, A100, L4) through familiar HPC directives. Automatic resource mapping to Kubernetes.',
    icon: CpuChipIcon,
    code: '#SBATCH --gpus=8\n→ nvidia.com/gpu: 8',
  },
  {
    name: 'Job Management',
    description: 'Full CLI for job lifecycle: submit, queue, cancel, logs. Familiar workflow for HPC users.',
    icon: ServerStackIcon,
    code: 'quantum submit job.sh\nquantum queue\nquantum logs 123',
  },
  {
    name: 'Open Source',
    description: 'Apache 2.0 licensed. Self-host on your own infrastructure. No vendor lock-in.',
    icon: ShieldCheckIcon,
    code: 'git clone quantum\nmake build\n./quantum submit',
  },
];

export default function Features() {
  return (
    <section id="features" className="py-24 bg-dark-900">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        {/* Section Header */}
        <div className="text-center mb-16">
          <h2 className="text-sm font-semibold text-accent uppercase tracking-wide mb-4">
            How It Works
          </h2>
          <p className="section-heading text-white mb-6">
            HPC Scripts → Kubernetes
            <br />
            <span className="gradient-text">In One Command</span>
          </p>
          <p className="section-subheading mx-auto">
            Quantum translates your existing HPC scripts to Kubernetes-native resources,
            then routes them to the optimal cloud and scheduler.
          </p>
        </div>

        {/* Features Grid */}
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-6">
          {features.map((feature, index) => (
            <div
              key={feature.name}
              className="card card-hover group"
              style={{ animationDelay: `${index * 50}ms` }}
            >
              <div className="w-12 h-12 rounded-xl bg-accent/10 flex items-center justify-center mb-4 group-hover:bg-accent/20 transition-colors">
                <feature.icon className="h-6 w-6 text-accent" />
              </div>
              <h3 className="text-lg font-semibold text-white mb-2">{feature.name}</h3>
              <p className="text-sm text-white/60 mb-4">{feature.description}</p>
              <pre className="text-xs font-mono text-accent/70 bg-dark-800 rounded-lg p-3 overflow-x-auto">
                {feature.code}
              </pre>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
