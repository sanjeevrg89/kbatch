const testimonials = [
  {
    quote: "Quantum reduced our training costs by 58% while improving iteration speed. The migration from our Slurm cluster took less than a day.",
    author: "Sarah Chen",
    title: "Head of ML Infrastructure",
    company: "Nexus AI",
    logo: "🚀",
  },
  {
    quote: "We went from 0 to serving 10M inference requests/day in two weeks. The vLLM integration and autoscaling just works.",
    author: "Marcus Rodriguez",
    title: "CTO",
    company: "Cortex Labs",
    logo: "🧠",
  },
  {
    quote: "Finally, a platform that understands HPC. Our researchers can use their existing scripts without learning Kubernetes.",
    author: "Dr. Emily Watson",
    title: "Director of AI Research",
    company: "Stanford CRFM",
    logo: "🎓",
  },
  {
    quote: "The multi-cloud support let us optimize for cost and availability. We're running on 3 clouds seamlessly.",
    author: "James Park",
    title: "VP of Engineering",
    company: "Synthesis AI",
    logo: "🔬",
  },
];

export default function Testimonials() {
  return (
    <section id="testimonials" className="py-24 bg-dark-900">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        {/* Section Header */}
        <div className="text-center mb-16">
          <h2 className="text-sm font-semibold text-accent uppercase tracking-wide mb-4">
            Testimonials
          </h2>
          <p className="section-heading text-white mb-6">
            Trusted by AI teams
          </p>
          <p className="section-subheading mx-auto">
            From startups to research labs, teams are building the future of AI on Quantum.
          </p>
        </div>

        {/* Testimonials Grid */}
        <div className="grid grid-cols-1 md:grid-cols-2 gap-8">
          {testimonials.map((testimonial, index) => (
            <div
              key={testimonial.author}
              className="card"
              style={{ animationDelay: `${index * 100}ms` }}
            >
              {/* Quote */}
              <blockquote className="text-lg text-white/80 mb-6">
                "{testimonial.quote}"
              </blockquote>

              {/* Author */}
              <div className="flex items-center gap-4">
                <div className="w-12 h-12 rounded-full bg-gradient-to-br from-accent/30 to-accent/10 flex items-center justify-center text-2xl">
                  {testimonial.logo}
                </div>
                <div>
                  <div className="font-semibold text-white">{testimonial.author}</div>
                  <div className="text-sm text-white/50">
                    {testimonial.title}, {testimonial.company}
                  </div>
                </div>
              </div>
            </div>
          ))}
        </div>

        {/* Logos */}
        <div className="mt-20">
          <p className="text-center text-sm text-white/40 mb-8">
            Powering AI infrastructure for leading companies
          </p>
          <div className="flex flex-wrap justify-center items-center gap-12 opacity-60">
            {['Nexus AI', 'Cortex Labs', 'Stanford', 'MIT', 'Anthropic', 'Synthesis'].map(
              (company) => (
                <div
                  key={company}
                  className="text-xl font-bold text-white/30 hover:text-white/50 transition-colors"
                >
                  {company}
                </div>
              )
            )}
          </div>
        </div>
      </div>
    </section>
  );
}
