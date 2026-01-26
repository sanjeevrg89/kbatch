import {
  CpuChipIcon,
  BoltIcon,
  CurrencyDollarIcon,
  CloudIcon,
  CodeBracketIcon,
  ShieldCheckIcon,
  ArrowPathIcon,
  ServerStackIcon,
} from '@heroicons/react/24/outline';

const features = [
  {
    name: 'Zero Migration',
    description: 'Your existing Slurm, LSF, PBS scripts work unchanged. No YAML, no rewrites.',
    icon: CodeBracketIcon,
  },
  {
    name: 'Instant GPU Access',
    description: 'H100, A100, L4 GPUs available in under 2 minutes. No capacity planning.',
    icon: BoltIcon,
  },
  {
    name: '60% Cost Savings',
    description: 'Spot instances, auto-scaling, and intelligent scheduling cut your GPU costs.',
    icon: CurrencyDollarIcon,
  },
  {
    name: 'Multi-Cloud',
    description: 'Run on AWS, GCP, Azure, or CoreWeave. One interface, any cloud.',
    icon: CloudIcon,
  },
  {
    name: 'Auto-Scaling',
    description: 'Scale from 1 to 1000+ GPUs automatically. Pay only for what you use.',
    icon: ArrowPathIcon,
  },
  {
    name: 'Enterprise Security',
    description: 'SOC2 compliant. VPC isolation, mTLS, audit logs, RBAC built-in.',
    icon: ShieldCheckIcon,
  },
  {
    name: 'Gang Scheduling',
    description: 'Kueue-powered scheduling for distributed training. Fair share, preemption.',
    icon: CpuChipIcon,
  },
  {
    name: 'Managed Inference',
    description: 'Deploy vLLM, TGI, Triton with autoscaling. 99.9% uptime SLA.',
    icon: ServerStackIcon,
  },
];

export default function Features() {
  return (
    <section id="features" className="py-24 bg-dark-900">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        {/* Section Header */}
        <div className="text-center mb-16">
          <h2 className="text-sm font-semibold text-accent uppercase tracking-wide mb-4">
            Features
          </h2>
          <p className="section-heading text-white mb-6">
            Everything you need for
            <br />
            <span className="gradient-text">AI at scale</span>
          </p>
          <p className="section-subheading mx-auto">
            From training to inference, Quantum handles the infrastructure
            so you can focus on building AI.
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
              <p className="text-sm text-white/60">{feature.description}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
