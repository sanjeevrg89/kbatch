import { useState } from 'react';
import { Link } from 'react-router-dom';
import { Bars3Icon, XMarkIcon, ChevronDownIcon } from '@heroicons/react/24/outline';
import clsx from 'clsx';

const navigation = [
  {
    name: 'Products',
    items: [
      { name: 'Cloud Platform', href: '/cloud', description: 'Managed GPU clusters' },
      { name: 'Inference', href: '/inference', description: 'Deploy models at scale' },
      { name: 'Training', href: '/training', description: 'Distributed training' },
    ],
  },
  {
    name: 'Solutions',
    items: [
      { name: 'AI Startups', href: '/solutions/startups', description: 'Scale your AI' },
      { name: 'Enterprise', href: '/solutions/enterprise', description: 'Enterprise-grade' },
      { name: 'Research', href: '/solutions/research', description: 'Academic pricing' },
    ],
  },
  { name: 'Pricing', href: '/pricing' },
  { name: 'Docs', href: '/docs' },
  { name: 'Blog', href: '/blog' },
];

export default function Navbar() {
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [openDropdown, setOpenDropdown] = useState<string | null>(null);

  return (
    <header className="fixed top-0 left-0 right-0 z-50 bg-dark-900/80 backdrop-blur-xl border-b border-white/5">
      <nav className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="flex h-16 items-center justify-between">
          {/* Logo */}
          <div className="flex items-center">
            <Link to="/" className="flex items-center gap-2">
              <span className="text-2xl">⚛️</span>
              <span className="text-xl font-bold text-white">Quantum</span>
            </Link>
          </div>

          {/* Desktop Navigation */}
          <div className="hidden lg:flex lg:items-center lg:gap-8">
            {navigation.map((item) =>
              'items' in item ? (
                <div
                  key={item.name}
                  className="relative"
                  onMouseEnter={() => setOpenDropdown(item.name)}
                  onMouseLeave={() => setOpenDropdown(null)}
                >
                  <button className="nav-link flex items-center gap-1">
                    {item.name}
                    <ChevronDownIcon className="h-4 w-4" />
                  </button>

                  {openDropdown === item.name && (
                    <div className="absolute top-full left-0 mt-2 w-64 rounded-xl bg-dark-800 border border-white/10 p-2 shadow-xl animate-slide-down">
                      {item.items.map((subItem) => (
                        <Link
                          key={subItem.name}
                          to={subItem.href}
                          className="block rounded-lg px-4 py-3 hover:bg-white/5 transition-colors"
                        >
                          <div className="text-sm font-medium text-white">{subItem.name}</div>
                          <div className="text-xs text-white/50">{subItem.description}</div>
                        </Link>
                      ))}
                    </div>
                  )}
                </div>
              ) : (
                <Link key={item.name} to={item.href} className="nav-link">
                  {item.name}
                </Link>
              )
            )}
          </div>

          {/* CTA Buttons */}
          <div className="hidden lg:flex lg:items-center lg:gap-4">
            <Link to="/login" className="btn-ghost">
              Sign in
            </Link>
            <Link to="/signup" className="btn-primary">
              Get Started
            </Link>
          </div>

          {/* Mobile menu button */}
          <button
            type="button"
            className="lg:hidden p-2 text-white/70 hover:text-white"
            onClick={() => setMobileMenuOpen(!mobileMenuOpen)}
          >
            {mobileMenuOpen ? (
              <XMarkIcon className="h-6 w-6" />
            ) : (
              <Bars3Icon className="h-6 w-6" />
            )}
          </button>
        </div>

        {/* Mobile menu */}
        {mobileMenuOpen && (
          <div className="lg:hidden py-4 border-t border-white/10">
            {navigation.map((item) =>
              'items' in item ? (
                <div key={item.name} className="py-2">
                  <div className="px-4 py-2 text-sm font-medium text-white/50">{item.name}</div>
                  {item.items.map((subItem) => (
                    <Link
                      key={subItem.name}
                      to={subItem.href}
                      className="block px-8 py-2 text-sm text-white/70 hover:text-white"
                      onClick={() => setMobileMenuOpen(false)}
                    >
                      {subItem.name}
                    </Link>
                  ))}
                </div>
              ) : (
                <Link
                  key={item.name}
                  to={item.href}
                  className="block px-4 py-2 text-sm text-white/70 hover:text-white"
                  onClick={() => setMobileMenuOpen(false)}
                >
                  {item.name}
                </Link>
              )
            )}
            <div className="mt-4 px-4 flex flex-col gap-2">
              <Link to="/login" className="btn-secondary text-center">
                Sign in
              </Link>
              <Link to="/signup" className="btn-primary text-center">
                Get Started
              </Link>
            </div>
          </div>
        )}
      </nav>
    </header>
  );
}
