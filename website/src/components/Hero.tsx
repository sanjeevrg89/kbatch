import { Link } from 'react-router-dom';
import { ArrowRightIcon, PlayIcon } from '@heroicons/react/24/outline';

export default function Hero() {
  return (
    <section className="relative min-h-screen flex items-center justify-center overflow-hidden">
      {/* Background Effects */}
      <div className="absolute inset-0 hero-gradient" />
      <div className="absolute inset-0 grid-pattern" />
      <div className="absolute inset-0 noise pointer-events-none" />

      {/* Floating GPU Card Visual */}
      <div className="absolute right-0 top-1/2 -translate-y-1/2 w-1/2 h-full opacity-20 lg:opacity-30">
        <div className="absolute right-20 top-1/4 w-64 h-40 bg-gradient-to-br from-accent/30 to-accent/5 rounded-2xl transform rotate-12 animate-float" />
        <div className="absolute right-40 top-1/2 w-48 h-32 bg-gradient-to-br from-accent/20 to-transparent rounded-xl transform -rotate-6 animate-float delay-200" />
        <div className="absolute right-10 bottom-1/4 w-56 h-36 bg-gradient-to-br from-accent/25 to-accent/5 rounded-2xl transform rotate-3 animate-float delay-400" />
      </div>

      <div className="relative z-10 max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 pt-32 pb-20">
        <div className="max-w-4xl">
          {/* Badge */}
          <div className="inline-flex items-center gap-2 px-4 py-2 rounded-full bg-accent/10 border border-accent/20 mb-8 animate-fade-in">
            <span className="relative flex h-2 w-2">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-accent opacity-75"></span>
              <span className="relative inline-flex rounded-full h-2 w-2 bg-accent"></span>
            </span>
            <span className="text-sm font-medium text-accent">Now available: H100 clusters</span>
          </div>

          {/* Headline */}
          <h1 className="section-heading mb-6 animate-fade-in">
            <span className="text-white">GPU Cloud for</span>
            <br />
            <span className="gradient-text">AI Infrastructure</span>
          </h1>

          {/* Subheadline */}
          <p className="section-subheading mb-10 animate-fade-in delay-100">
            Run your existing HPC scripts on cloud-native Kubernetes.
            Zero YAML required. 60% lower costs. Instant GPU access.
          </p>

          {/* CTA Buttons */}
          <div className="flex flex-wrap gap-4 mb-16 animate-fade-in delay-200">
            <Link to="/signup" className="btn-primary group">
              Start for free
              <ArrowRightIcon className="ml-2 h-4 w-4 group-hover:translate-x-1 transition-transform" />
            </Link>
            <button className="btn-secondary group">
              <PlayIcon className="mr-2 h-4 w-4" />
              Watch demo
            </button>
          </div>

          {/* Stats */}
          <div className="grid grid-cols-2 md:grid-cols-4 gap-8 animate-fade-in delay-300">
            {[
              { value: '99.9%', label: 'Uptime SLA' },
              { value: '60%', label: 'Cost savings' },
              { value: '<2min', label: 'GPU provisioning' },
              { value: '50k+', label: 'Jobs/month' },
            ].map((stat) => (
              <div key={stat.label}>
                <div className="text-3xl md:text-4xl font-bold text-white">{stat.value}</div>
                <div className="text-sm text-white/50">{stat.label}</div>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* Scroll indicator */}
      <div className="absolute bottom-8 left-1/2 -translate-x-1/2 animate-bounce">
        <div className="w-6 h-10 rounded-full border-2 border-white/20 flex items-start justify-center p-2">
          <div className="w-1 h-2 bg-white/40 rounded-full" />
        </div>
      </div>
    </section>
  );
}
