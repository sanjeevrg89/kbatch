import { useState } from 'react';
import { BrowserRouter, Routes, Route } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import Layout from './components/Layout';
import Dashboard from './pages/Dashboard';
import Jobs from './pages/Jobs';
import Inference from './pages/Inference';
import Cost from './pages/Cost';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 5000,
      retry: 1,
    },
  },
});

// Placeholder pages
const Clusters = () => (
  <div>
    <h1 className="text-2xl font-semibold text-gray-900">Clusters</h1>
    <p className="mt-4 text-gray-500">Cluster management coming soon...</p>
  </div>
);

const Queues = () => (
  <div>
    <h1 className="text-2xl font-semibold text-gray-900">Queues</h1>
    <p className="mt-4 text-gray-500">Queue management coming soon...</p>
  </div>
);

const Settings = () => (
  <div>
    <h1 className="text-2xl font-semibold text-gray-900">Settings</h1>
    <p className="mt-4 text-gray-500">Settings page coming soon...</p>
  </div>
);

function App() {
  const [sidebarOpen, setSidebarOpen] = useState(false);

  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <Layout sidebarOpen={sidebarOpen} setSidebarOpen={setSidebarOpen}>
          <Routes>
            <Route path="/" element={<Dashboard />} />
            <Route path="/jobs" element={<Jobs />} />
            <Route path="/inference" element={<Inference />} />
            <Route path="/clusters" element={<Clusters />} />
            <Route path="/queues" element={<Queues />} />
            <Route path="/cost" element={<Cost />} />
            <Route path="/settings" element={<Settings />} />
          </Routes>
        </Layout>
      </BrowserRouter>
    </QueryClientProvider>
  );
}

export default App;
