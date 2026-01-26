import { BrowserRouter, Routes, Route } from 'react-router-dom';
import Navbar from './components/Navbar';
import Footer from './components/Footer';
import Home from './pages/Home';

// Placeholder pages
const ComingSoon = ({ title }: { title: string }) => (
  <div className="min-h-screen flex items-center justify-center bg-dark-900">
    <div className="text-center">
      <h1 className="text-4xl font-bold text-white mb-4">{title}</h1>
      <p className="text-white/60">Coming soon...</p>
    </div>
  </div>
);

function App() {
  return (
    <BrowserRouter>
      <div className="min-h-screen bg-dark-900">
        <Navbar />
        <main>
          <Routes>
            <Route path="/" element={<Home />} />
            <Route path="/cloud" element={<ComingSoon title="Cloud Platform" />} />
            <Route path="/training" element={<ComingSoon title="Training" />} />
            <Route path="/inference" element={<ComingSoon title="Inference" />} />
            <Route path="/finetune" element={<ComingSoon title="Fine-tuning" />} />
            <Route path="/pricing" element={<ComingSoon title="Pricing" />} />
            <Route path="/docs" element={<ComingSoon title="Documentation" />} />
            <Route path="/blog" element={<ComingSoon title="Blog" />} />
            <Route path="/about" element={<ComingSoon title="About" />} />
            <Route path="/contact" element={<ComingSoon title="Contact" />} />
            <Route path="/login" element={<ComingSoon title="Sign In" />} />
            <Route path="/signup" element={<ComingSoon title="Get Started" />} />
            <Route path="*" element={<ComingSoon title="Page Not Found" />} />
          </Routes>
        </main>
        <Footer />
      </div>
    </BrowserRouter>
  );
}

export default App;
