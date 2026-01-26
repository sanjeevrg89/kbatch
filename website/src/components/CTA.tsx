import { Link } from 'react-router-dom';
import { ArrowRightIcon } from '@heroicons/react/24/outline';

export default function CTA() {
  return (
    <section className="py-24 bg-dark-900 relative overflow-hidden">
      {/* Background gradient */}
      <div className="absolute inset-0 bg-gradient-to-t from-accent/10 to-transparent" />
      <div className="absolute inset-0 grid-pattern opacity-50" />

      <div className="relative max-w-4xl mx-auto px-4 sm:px-6 lg:px-8 text-center">
        <h2 className="text-4xl md:text-5xl font-bold text-white mb-6">
          Ready to accelerate your AI?
        </h2>
        <p className="text-xl text-white/60 mb-10 max-w-2xl mx-auto">
          Get started with 100 free GPU-hours. No credit card required.
          Scale to thousands of GPUs when you're ready.
        </p>

        <div className="flex flex-wrap justify-center gap-4">
          <Link to="/signup" className="btn-primary text-lg px-8 py-4 group">
            Start for free
            <ArrowRightIcon className="ml-2 h-5 w-5 group-hover:translate-x-1 transition-transform" />
          </Link>
          <Link to="/contact" className="btn-secondary text-lg px-8 py-4">
            Talk to sales
          </Link>
        </div>

        <p className="mt-8 text-sm text-white/40">
          No credit card required · Free tier available · Enterprise plans available
        </p>
      </div>
    </section>
  );
}
