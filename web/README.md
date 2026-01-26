# QuantumHPC Dashboard

React-based web dashboard for QuantumHPC.

## Features

- **Dashboard**: Overview of jobs, inference, resources, and costs
- **Jobs**: Submit, monitor, and manage training/batch jobs
- **Inference**: Deploy and manage inference services
- **Clusters**: View and manage connected clusters
- **Queues**: Monitor Kueue queues and workloads
- **Cost**: Analyze costs with interactive charts

## Getting Started

### Prerequisites

- Node.js 18+
- npm or yarn

### Installation

```bash
cd web
npm install
```

### Development

```bash
npm run dev
```

The dashboard will be available at `http://localhost:3000`.

### Build

```bash
npm run build
```

Built files will be in the `dist/` directory.

## Tech Stack

- **React 18** - UI framework
- **TypeScript** - Type safety
- **Vite** - Build tool
- **Tailwind CSS** - Styling
- **React Query** - Data fetching
- **Recharts** - Charts
- **React Router** - Routing
- **Headless UI** - Accessible components
- **Heroicons** - Icons

## Project Structure

```
web/
├── src/
│   ├── api/           # API client
│   ├── components/    # Reusable components
│   ├── hooks/         # React hooks
│   ├── pages/         # Page components
│   ├── styles/        # CSS styles
│   ├── types/         # TypeScript types
│   ├── App.tsx        # Main app component
│   └── main.tsx       # Entry point
├── index.html
├── package.json
├── tailwind.config.js
├── tsconfig.json
└── vite.config.ts
```

## API Integration

The dashboard connects to the QuantumHPC API server at `/api/v1`. In development, requests are proxied to `http://localhost:8080`.

### Authentication

Set your API key in localStorage:

```javascript
localStorage.setItem('quantum_api_key', 'qhpc_your_key_here');
```

## Scripts

| Command | Description |
|---------|-------------|
| `npm run dev` | Start development server |
| `npm run build` | Build for production |
| `npm run preview` | Preview production build |
| `npm run lint` | Run ESLint |
| `npm run typecheck` | Run TypeScript checks |
