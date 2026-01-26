import Hero from '../components/Hero';
import Features from '../components/Features';
import Products from '../components/Products';
import Testimonials from '../components/Testimonials';
import Pricing from '../components/Pricing';
import CTA from '../components/CTA';

export default function Home() {
  return (
    <>
      <Hero />
      <Features />
      <Products />
      <Testimonials />
      <Pricing />
      <CTA />
    </>
  );
}
