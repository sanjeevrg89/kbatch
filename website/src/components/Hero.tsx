import { Link } from 'react-router-dom';
import { ArrowRightIcon, PlayIcon } from '@heroicons/react/24/outline';

export default function Hero() {
  return (
    <section className="relative min-h-screen flex items-center justify-center overflow-hidden">
      {/* Background Effects */}
      <div className="absolute inset-0 hero-gradient" />
      <div className="absolute inset-0 grid-pattern" />
      <div className="absolute inset-0 noise pointer-events-none" />

      {/* Code Preview Visual */}
      <div className="absolute right-0 top-1/2 -translate-y-1/2 w-1/2 h-full hidden lg:flex items-center justify-center opacity-40">
        <pre className="text-xs text-accent/80 font-mono bg-dark-800/50 p-6 rounded-xl border border-accent/20 transform rotate-3 shadow-2xl">
{`#!/bin/bash
#SBATCH --job-name=llama-train
#SBATCH --nodes=4
#SBATCH --gpus-per-node=8
#SBATCH --time=72:00:00

torchrun --nproc_per_node=8 \\
  train.py --model llama-70b`}
        </pre>
        <div className="absolute top-1/2 left-1/2 transform -translate-x-1/2 -translate-y-1/2">
          <div className="text-6xl animate-pulse">→</div>
        </div>
        <pre className="text-xs text-white/60 font-mono bg-dark-800/50 p-6 rounded-xl border border-white/10 transform -rotate-2 ml-8 shadow-2xl">
{`apiVersion: kubeflow.org/v1
kind: PyTorchJob
metadata:
  name: llama-train
spec:
  pytorchReplicaSpecs:
    Worker:
      replicas: 4`}
        </pre>
      </div>

      <div className="relative z-10 max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 pt-32 pb-20">
        <div className="max-w-4xl">
          {/* Badge */}
          <div className="inline-flex items-center gap-2 px-4 py-2 rounded-full bg-accent/10 border border-accent/20 mb-8 animate-fade-in">
            <span className="relative flex h-2 w-2">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-accent opacity-75"></span>
              <span className="relative inline-flex rounded-full h-2 w-2 bg-accent"></span>
            </span>
            <span className="text-sm font-medium text-accent">Slurm • LSF • PBS • Grid Engine supported</span>
          </div>

          {/* Headline */}
          <h1 className="section-heading mb-6 animate-fade-in">
            <span className="text-white">Your HPC Scripts.</span>
            <br />
            <span className="gradient-text">Cloud-Native Kubernetes.</span>
          </h1>

          {/* Subheadline */}
          <p className="section-subheading mb-10 animate-fade-in delay-100">
            Run your existing Slurm, LSF, and PBS scripts on Kubernetes without changing a single line.
            Auto-detect PyTorch, TensorFlow, Ray, MPI workloads. Route to the cheapest cloud automatically.
          </p>

          {/* Code Example */}
          <div className="bg-dark-800 rounded-xl p-4 mb-10 border border-white/10 animate-fade-in delay-150">
            <div className="flex items-center gap-2 mb-3">
              <div className="w-3 h-3 rounded-full bg-red-500/80" />
              <div className="w-3 h-3 rounded-full bg-yellow-500/80" />
              <div className="w-3 h-3 rounded-full bg-green-500/80" />
              <span className="ml-2 text-xs text-white/40 font-mono">terminal</span>
            </div>
            <code className="text-sm font-mono">
              <span className="text-white/50">$</span>{' '}
              <span className="text-accent">quantum submit</span>{' '}
              <span className="text-white">train.sh</span>
              <br />
              <span className="text-white/50">⚛️  Detected: Slurm → PyTorch (4 nodes, 32 GPUs)</span>
              <br />
              <span className="text-white/50">🎯  Backend: Kueue (gang scheduling)</span>
              <br />
              <span className="text-white/50">☁️  Cloud: AWS EKS + Kueue</span>
              <br />
              <span className="text-green-400">✅ Submitted batch job 123456</span>
            </code>
          </div>

          {/* CTA Buttons */}
          <div className="flex flex-wrap gap-4 mb-16 animate-fade-in delay-200">
            <Link to="/docs/quickstart" className="btn-primary group">
              Get Started
              <ArrowRightIcon className="ml-2 h-4 w-4 group-hover:translate-x-1 transition-transform" />
            </Link>
            <a href="https://github.com/sanjeevrg89/quantumhpc" className="btn-secondary group">
              <svg className="mr-2 h-4 w-4" fill="currentColor" viewBox="0 0 24 24">
                <path fillRule="evenodd" d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.531 1.032 1.531 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0112 6.844c.85.004 1.705.115 2.504.337 1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.019 10.019 0 0022 12.017C22 6.484 17.522 2 12 2z" clipRule="evenodd" />
              </svg>
              View on GitHub
            </a>
          </div>

          {/* Stats */}
          <div className="grid grid-cols-2 md:grid-cols-4 gap-8 animate-fade-in delay-300">
            {[
              { value: '4', label: 'HPC Schedulers' },
              { value: '13', label: 'ML Frameworks' },
              { value: '3', label: 'Clouds (AWS, Azure, GCP)' },
              { value: '0', label: 'Lines to Change' },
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
