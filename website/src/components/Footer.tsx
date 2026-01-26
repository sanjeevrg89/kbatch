import { Link } from 'react-router-dom';

const footerLinks = {
  Products: [
    { name: 'Cloud Platform', href: '/cloud' },
    { name: 'Training', href: '/training' },
    { name: 'Inference', href: '/inference' },
    { name: 'Fine-tuning', href: '/finetune' },
    { name: 'Pricing', href: '/pricing' },
  ],
  Developers: [
    { name: 'Documentation', href: '/docs' },
    { name: 'API Reference', href: '/docs/api' },
    { name: 'CLI Guide', href: '/docs/cli' },
    { name: 'Examples', href: '/docs/examples' },
    { name: 'Status', href: 'https://status.quantum.ai', external: true },
  ],
  Company: [
    { name: 'About', href: '/about' },
    { name: 'Blog', href: '/blog' },
    { name: 'Careers', href: '/careers' },
    { name: 'Press', href: '/press' },
    { name: 'Contact', href: '/contact' },
  ],
  Legal: [
    { name: 'Privacy', href: '/privacy' },
    { name: 'Terms', href: '/terms' },
    { name: 'Security', href: '/security' },
    { name: 'SLA', href: '/sla' },
  ],
};

const socialLinks = [
  { name: 'Twitter', href: 'https://twitter.com/quantumai', icon: 'X' },
  { name: 'GitHub', href: 'https://github.com/quantum', icon: 'GH' },
  { name: 'LinkedIn', href: 'https://linkedin.com/company/quantum', icon: 'in' },
  { name: 'Discord', href: 'https://discord.gg/quantum', icon: 'DC' },
];

export default function Footer() {
  return (
    <footer className="bg-dark-950 border-t border-white/5">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-16">
        <div className="grid grid-cols-2 md:grid-cols-6 gap-8">
          {/* Logo & Description */}
          <div className="col-span-2">
            <Link to="/" className="flex items-center gap-2 mb-4">
              <span className="text-2xl">⚛️</span>
              <span className="text-xl font-bold text-white">Quantum</span>
            </Link>
            <p className="text-sm text-white/50 mb-6 max-w-xs">
              GPU cloud infrastructure for AI training and inference.
              Run your HPC scripts on Kubernetes.
            </p>
            <div className="flex gap-4">
              {socialLinks.map((social) => (
                <a
                  key={social.name}
                  href={social.href}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="w-8 h-8 rounded-lg bg-white/5 flex items-center justify-center text-white/50 hover:text-white hover:bg-white/10 transition-colors text-xs font-bold"
                >
                  {social.icon}
                </a>
              ))}
            </div>
          </div>

          {/* Links */}
          {Object.entries(footerLinks).map(([category, links]) => (
            <div key={category}>
              <h3 className="text-sm font-semibold text-white mb-4">{category}</h3>
              <ul className="space-y-3">
                {links.map((link) => (
                  <li key={link.name}>
                    {link.external ? (
                      <a
                        href={link.href}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="text-sm text-white/50 hover:text-white transition-colors"
                      >
                        {link.name}
                      </a>
                    ) : (
                      <Link
                        to={link.href}
                        className="text-sm text-white/50 hover:text-white transition-colors"
                      >
                        {link.name}
                      </Link>
                    )}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>

        {/* Bottom */}
        <div className="mt-16 pt-8 border-t border-white/5 flex flex-col md:flex-row justify-between items-center gap-4">
          <p className="text-sm text-white/40">
            © {new Date().getFullYear()} Quantum AI, Inc. All rights reserved.
          </p>
          <div className="flex items-center gap-6">
            <span className="text-sm text-white/40">SOC2 Compliant</span>
            <span className="text-sm text-white/40">GDPR Ready</span>
            <span className="text-sm text-white/40">ISO 27001</span>
          </div>
        </div>
      </div>
    </footer>
  );
}
