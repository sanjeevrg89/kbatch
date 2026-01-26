import { CheckIcon } from '@heroicons/react/24/outline';

const hpcSchedulers = [
  { name: 'Slurm', directive: '#SBATCH', status: 'Full support' },
  { name: 'IBM LSF', directive: '#BSUB', status: 'Full support' },
  { name: 'PBS/Torque', directive: '#PBS', status: 'Full support' },
  { name: 'Grid Engine', directive: '#$', status: 'Full support' },
];

const frameworks = [
  { name: 'PyTorch', type: 'Training', output: 'PyTorchJob' },
  { name: 'TensorFlow', type: 'Training', output: 'TFJob' },
  { name: 'JAX', type: 'Training', output: 'PyTorchJob' },
  { name: 'Ray', type: 'Distributed', output: 'RayJob' },
  { name: 'MPI', type: 'HPC', output: 'MPIJob' },
  { name: 'Spark', type: 'Analytics', output: 'SparkApplication' },
  { name: 'Dask', type: 'Analytics', output: 'DaskJob' },
  { name: 'Horovod', type: 'Training', output: 'MPIJob' },
  { name: 'DeepSpeed', type: 'Training', output: 'PyTorchJob' },
  { name: 'vLLM', type: 'Inference', output: 'Deployment' },
  { name: 'KServe', type: 'Inference', output: 'InferenceService' },
  { name: 'XGBoost', type: 'ML', output: 'XGBoostJob' },
  { name: 'Triton', type: 'Inference', output: 'Deployment' },
];

const cloudProviders = [
  { name: 'AWS', gpus: 'H100, A100, L4', region: 'Global', highlight: true, status: 'Terraform Ready' },
  { name: 'Azure', gpus: 'H100, A100, MI300X', region: 'Global', highlight: true, status: 'Terraform Ready' },
  { name: 'GCP', gpus: 'H100, A100, TPU v5', region: 'Global', highlight: true, status: 'Terraform Ready' },
  { name: 'CoreWeave', gpus: 'H200, H100, A100', region: 'US', highlight: false, status: 'Cost Routing' },
  { name: 'Lambda', gpus: 'H100, A100', region: 'US', highlight: false, status: 'Cost Routing' },
  { name: 'Oracle', gpus: 'A100, MI300X', region: 'Global', highlight: false, status: 'Cost Routing' },
];

export default function Products() {
  return (
    <section id="products" className="py-24 bg-dark-800">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        {/* Section Header */}
        <div className="text-center mb-16">
          <h2 className="text-sm font-semibold text-accent uppercase tracking-wide mb-4">
            Supported Platforms
          </h2>
          <p className="section-heading text-white mb-6">
            From Any HPC Scheduler
            <br />
            <span className="gradient-text">To Any Cloud</span>
          </p>
        </div>

        {/* HPC Schedulers */}
        <div className="mb-16">
          <h3 className="text-xl font-bold text-white mb-6 text-center">HPC Schedulers</h3>
          <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
            {hpcSchedulers.map((scheduler) => (
              <div key={scheduler.name} className="card text-center">
                <div className="text-2xl font-bold text-white mb-2">{scheduler.name}</div>
                <code className="text-sm text-accent font-mono">{scheduler.directive}</code>
                <div className="mt-2 text-xs text-green-400 flex items-center justify-center gap-1">
                  <CheckIcon className="h-4 w-4" />
                  {scheduler.status}
                </div>
              </div>
            ))}
          </div>
        </div>

        {/* Frameworks */}
        <div className="mb-16">
          <h3 className="text-xl font-bold text-white mb-6 text-center">13+ ML/HPC Frameworks</h3>
          <div className="grid grid-cols-2 md:grid-cols-4 lg:grid-cols-5 gap-3">
            {frameworks.map((framework) => (
              <div
                key={framework.name}
                className="bg-white/5 rounded-lg p-4 border border-white/10 hover:border-accent/30 transition-colors"
              >
                <div className="font-semibold text-white">{framework.name}</div>
                <div className="text-xs text-white/50">{framework.type}</div>
                <div className="text-xs text-accent mt-1">→ {framework.output}</div>
              </div>
            ))}
          </div>
        </div>

        {/* Cloud Providers */}
        <div>
          <h3 className="text-xl font-bold text-white mb-6 text-center">Cloud Providers</h3>
          <div className="grid grid-cols-2 md:grid-cols-3 gap-4">
            {cloudProviders.map((provider) => (
              <div
                key={provider.name}
                className={`rounded-lg p-4 border transition-colors ${
                  provider.highlight
                    ? 'bg-accent/10 border-accent/30 hover:border-accent/50'
                    : 'bg-white/5 border-white/10 hover:border-white/20'
                }`}
              >
                <div className="font-semibold text-white">{provider.name}</div>
                <div className="text-xs text-white/50">{provider.gpus}</div>
                <div className="text-xs text-white/40">{provider.region}</div>
                <div className={`text-xs mt-1 ${provider.highlight ? 'text-green-400' : 'text-accent'}`}>
                  {provider.status}
                </div>
              </div>
            ))}
          </div>
        </div>

        {/* Architecture Diagram */}
        <div className="mt-20">
          <h3 className="text-xl font-bold text-white mb-8 text-center">How It Works</h3>
          <div className="bg-dark-900 rounded-2xl p-8 border border-white/10">
            <div className="flex flex-col lg:flex-row items-center justify-between gap-8">
              {/* Input */}
              <div className="text-center">
                <div className="text-sm text-white/50 mb-2">Your Script</div>
                <div className="bg-dark-800 rounded-xl p-4 border border-white/10 font-mono text-sm">
                  <div className="text-accent">#SBATCH --gpus=8</div>
                  <div className="text-white/70">torchrun train.py</div>
                </div>
              </div>

              {/* Arrow */}
              <div className="text-4xl text-accent">→</div>

              {/* Quantum */}
              <div className="text-center">
                <div className="text-sm text-white/50 mb-2">Quantum</div>
                <div className="bg-accent/10 rounded-xl p-4 border border-accent/30">
                  <div className="text-white font-semibold">Parse → Detect → Translate</div>
                  <div className="text-sm text-white/60">Auto-select scheduler & cloud</div>
                </div>
              </div>

              {/* Arrow */}
              <div className="text-4xl text-accent">→</div>

              {/* Output */}
              <div className="text-center">
                <div className="text-sm text-white/50 mb-2">Kubernetes</div>
                <div className="bg-dark-800 rounded-xl p-4 border border-white/10 font-mono text-sm">
                  <div className="text-white/70">PyTorchJob</div>
                  <div className="text-white/70">on AWS EKS</div>
                  <div className="text-green-400">Running ✓</div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
