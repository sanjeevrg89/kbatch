import { Link } from 'react-router-dom';
import { CheckIcon } from '@heroicons/react/24/outline';

const tiers = [
  {
    name: 'Starter',
    description: 'For individuals and small teams getting started with AI.',
    price: 'Pay as you go',
    priceDetail: 'No minimum commitment',
    features: [
      'Access to all GPU types',
      'Basic support (24h response)',
      'Community Slack access',
      'Public documentation',
      '100 GPU-hours/month free',
    ],
    cta: 'Get started free',
    href: '/signup',
    highlight: false,
  },
  {
    name: 'Pro',
    description: 'For growing teams with production workloads.',
    price: '$499',
    priceDetail: '/month + usage',
    features: [
      'Everything in Starter',
      'Priority GPU access',
      'Priority support (4h response)',
      'Private Slack channel',
      'Spot instance automation',
      'Cost optimization tools',
      'SSO & team management',
    ],
    cta: 'Start free trial',
    href: '/signup?plan=pro',
    highlight: true,
  },
  {
    name: 'Enterprise',
    description: 'For organizations with custom requirements.',
    price: 'Custom',
    priceDetail: 'Volume discounts available',
    features: [
      'Everything in Pro',
      'Dedicated GPU clusters',
      '24/7 premium support',
      'Dedicated account manager',
      'Custom SLAs (99.99%)',
      'VPC peering & private network',
      'SOC2, HIPAA compliance',
      'On-premise deployment option',
    ],
    cta: 'Contact sales',
    href: '/contact',
    highlight: false,
  },
];

const comparison = [
  { feature: 'GPU Access', starter: '✓', pro: 'Priority', enterprise: 'Dedicated' },
  { feature: 'Support Response', starter: '24h', pro: '4h', enterprise: '1h / 24x7' },
  { feature: 'Uptime SLA', starter: '99.5%', pro: '99.9%', enterprise: '99.99%' },
  { feature: 'Spot Instances', starter: 'Manual', pro: 'Automated', enterprise: 'Automated' },
  { feature: 'Team Members', starter: '3', pro: 'Unlimited', enterprise: 'Unlimited' },
  { feature: 'Private Network', starter: '—', pro: '—', enterprise: '✓' },
  { feature: 'Compliance', starter: '—', pro: 'SOC2', enterprise: 'SOC2, HIPAA' },
];

export default function Pricing() {
  return (
    <section id="pricing" className="py-24 bg-dark-800">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        {/* Section Header */}
        <div className="text-center mb-16">
          <h2 className="text-sm font-semibold text-accent uppercase tracking-wide mb-4">
            Pricing
          </h2>
          <p className="section-heading text-white mb-6">
            Simple, transparent pricing
          </p>
          <p className="section-subheading mx-auto">
            Start free, scale as you grow. No hidden fees, no surprise bills.
          </p>
        </div>

        {/* Pricing Cards */}
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-8 mb-20">
          {tiers.map((tier) => (
            <div
              key={tier.name}
              className={`relative rounded-2xl p-8 ${
                tier.highlight
                  ? 'bg-gradient-to-b from-accent/20 to-accent/5 border-2 border-accent/30'
                  : 'bg-white/5 border border-white/10'
              }`}
            >
              {tier.highlight && (
                <div className="absolute -top-4 left-1/2 -translate-x-1/2">
                  <span className="px-4 py-1 bg-accent text-dark-900 text-xs font-bold rounded-full">
                    MOST POPULAR
                  </span>
                </div>
              )}

              <h3 className="text-xl font-bold text-white mb-2">{tier.name}</h3>
              <p className="text-sm text-white/60 mb-6">{tier.description}</p>

              <div className="mb-6">
                <span className="text-4xl font-bold text-white">{tier.price}</span>
                <span className="text-white/50 ml-1">{tier.priceDetail}</span>
              </div>

              <ul className="space-y-3 mb-8">
                {tier.features.map((feature) => (
                  <li key={feature} className="flex items-start gap-3">
                    <CheckIcon className="h-5 w-5 text-accent shrink-0 mt-0.5" />
                    <span className="text-sm text-white/80">{feature}</span>
                  </li>
                ))}
              </ul>

              <Link
                to={tier.href}
                className={`block text-center ${
                  tier.highlight ? 'btn-primary' : 'btn-secondary'
                }`}
              >
                {tier.cta}
              </Link>
            </div>
          ))}
        </div>

        {/* Comparison Table */}
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/10">
                <th className="text-left py-4 px-4 text-sm font-semibold text-white/60">
                  Compare plans
                </th>
                <th className="text-center py-4 px-4 text-sm font-semibold text-white">
                  Starter
                </th>
                <th className="text-center py-4 px-4 text-sm font-semibold text-accent">
                  Pro
                </th>
                <th className="text-center py-4 px-4 text-sm font-semibold text-white">
                  Enterprise
                </th>
              </tr>
            </thead>
            <tbody>
              {comparison.map((row) => (
                <tr key={row.feature} className="border-b border-white/5">
                  <td className="py-4 px-4 text-sm text-white/80">{row.feature}</td>
                  <td className="py-4 px-4 text-center text-sm text-white/60">
                    {row.starter}
                  </td>
                  <td className="py-4 px-4 text-center text-sm text-white">
                    {row.pro}
                  </td>
                  <td className="py-4 px-4 text-center text-sm text-white/60">
                    {row.enterprise}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </section>
  );
}
