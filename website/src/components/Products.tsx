import { Link } from 'react-router-dom';
import { ArrowRightIcon, CheckIcon } from '@heroicons/react/24/outline';

const products = [
  {
    name: 'Training',
    description: 'Distributed training for LLMs and foundation models',
    features: [
      'PyTorch, JAX, TensorFlow support',
      'Multi-node distributed training',
      'Automatic checkpointing',
      'NVLink & InfiniBand',
      'DeepSpeed, FSDP, Megatron',
    ],
    cta: 'Start training',
    href: '/training',
    highlight: false,
  },
  {
    name: 'Inference',
    description: 'Deploy models with industry-leading performance',
    features: [
      'vLLM, TGI, Triton support',
      'Autoscaling to demand',
      '99.9% uptime SLA',
      'KV cache optimization',
      'Batch inference & real-time',
    ],
    cta: 'Deploy now',
    href: '/inference',
    highlight: true,
  },
  {
    name: 'Fine-tuning',
    description: 'Customize models with your data',
    features: [
      'LoRA, QLoRA, full fine-tuning',
      'Managed datasets',
      'Evaluation pipelines',
      'Model versioning',
      'One-click deployment',
    ],
    cta: 'Fine-tune models',
    href: '/finetune',
    highlight: false,
  },
];

const gpus = [
  {
    name: 'NVIDIA H100',
    memory: '80GB HBM3',
    interconnect: 'NVLink 900GB/s',
    price: '$2.49/hr',
    available: true,
    badge: 'Popular',
  },
  {
    name: 'NVIDIA A100',
    memory: '80GB HBM2e',
    interconnect: 'NVLink 600GB/s',
    price: '$1.89/hr',
    available: true,
    badge: null,
  },
  {
    name: 'NVIDIA L4',
    memory: '24GB GDDR6',
    interconnect: 'PCIe 4.0',
    price: '$0.49/hr',
    available: true,
    badge: 'Best value',
  },
  {
    name: 'NVIDIA H200',
    memory: '141GB HBM3e',
    interconnect: 'NVLink 900GB/s',
    price: '$3.99/hr',
    available: false,
    badge: 'Coming soon',
  },
];

export default function Products() {
  return (
    <section id="products" className="py-24 bg-dark-800">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        {/* Section Header */}
        <div className="text-center mb-16">
          <h2 className="text-sm font-semibold text-accent uppercase tracking-wide mb-4">
            Products
          </h2>
          <p className="section-heading text-white mb-6">
            Built for AI workloads
          </p>
          <p className="section-subheading mx-auto">
            Whether you're training foundation models or serving millions of requests,
            we have the infrastructure.
          </p>
        </div>

        {/* Product Cards */}
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-8 mb-24">
          {products.map((product) => (
            <div
              key={product.name}
              className={`relative rounded-2xl p-8 ${
                product.highlight
                  ? 'bg-gradient-to-b from-accent/20 to-accent/5 border-2 border-accent/30'
                  : 'bg-white/5 border border-white/10'
              }`}
            >
              {product.highlight && (
                <div className="absolute -top-4 left-1/2 -translate-x-1/2">
                  <span className="px-4 py-1 bg-accent text-dark-900 text-xs font-bold rounded-full">
                    MOST POPULAR
                  </span>
                </div>
              )}

              <h3 className="text-2xl font-bold text-white mb-2">{product.name}</h3>
              <p className="text-white/60 mb-6">{product.description}</p>

              <ul className="space-y-3 mb-8">
                {product.features.map((feature) => (
                  <li key={feature} className="flex items-start gap-3">
                    <CheckIcon className="h-5 w-5 text-accent shrink-0 mt-0.5" />
                    <span className="text-sm text-white/80">{feature}</span>
                  </li>
                ))}
              </ul>

              <Link
                to={product.href}
                className={product.highlight ? 'btn-primary w-full' : 'btn-secondary w-full'}
              >
                {product.cta}
                <ArrowRightIcon className="ml-2 h-4 w-4" />
              </Link>
            </div>
          ))}
        </div>

        {/* GPU Showcase */}
        <div className="text-center mb-12">
          <h3 className="text-2xl font-bold text-white mb-4">Available GPUs</h3>
          <p className="text-white/60">Latest NVIDIA GPUs with high-speed interconnects</p>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
          {gpus.map((gpu) => (
            <div
              key={gpu.name}
              className={`card ${!gpu.available ? 'opacity-60' : 'card-hover'}`}
            >
              {gpu.badge && (
                <span
                  className={`inline-block px-2 py-1 text-xs font-medium rounded mb-4 ${
                    gpu.badge === 'Coming soon'
                      ? 'bg-white/10 text-white/60'
                      : gpu.badge === 'Popular'
                      ? 'bg-accent/20 text-accent'
                      : 'bg-blue-500/20 text-blue-400'
                  }`}
                >
                  {gpu.badge}
                </span>
              )}
              <h4 className="text-lg font-semibold text-white mb-4">{gpu.name}</h4>
              <dl className="space-y-2 text-sm">
                <div className="flex justify-between">
                  <dt className="text-white/50">Memory</dt>
                  <dd className="text-white">{gpu.memory}</dd>
                </div>
                <div className="flex justify-between">
                  <dt className="text-white/50">Interconnect</dt>
                  <dd className="text-white">{gpu.interconnect}</dd>
                </div>
                <div className="flex justify-between pt-2 border-t border-white/10">
                  <dt className="text-white/50">From</dt>
                  <dd className="text-accent font-semibold">{gpu.price}</dd>
                </div>
              </dl>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
