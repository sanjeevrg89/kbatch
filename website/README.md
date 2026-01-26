# Quantum Public Website

Marketing website for QuantumHPC, inspired by [crusoe.ai](https://crusoe.ai).

## Features

- Modern dark theme with accent color (#00FF94)
- Responsive design (mobile-first)
- Animated hero section
- Product showcase with GPU pricing
- Customer testimonials
- Pricing tiers comparison
- SEO optimized

## Tech Stack

- **React 18** - UI framework
- **TypeScript** - Type safety
- **Vite** - Build tool
- **Tailwind CSS** - Styling
- **Framer Motion** - Animations
- **React Router** - Routing
- **Headless UI** - Accessible components
- **Heroicons** - Icons

## Getting Started

### Prerequisites

- Node.js 18+
- npm or yarn

### Installation

```bash
cd website
npm install
```

### Development

```bash
npm run dev
```

The website will be available at `http://localhost:3001`.

### Build

```bash
npm run build
```

Built files will be in the `dist/` directory.

## Project Structure

```
website/
├── src/
│   ├── components/
│   │   ├── Navbar.tsx      # Navigation header
│   │   ├── Hero.tsx        # Hero section
│   │   ├── Features.tsx    # Features grid
│   │   ├── Products.tsx    # Products & GPU showcase
│   │   ├── Testimonials.tsx # Customer quotes
│   │   ├── Pricing.tsx     # Pricing tiers
│   │   ├── CTA.tsx         # Call-to-action section
│   │   └── Footer.tsx      # Site footer
│   ├── pages/
│   │   └── Home.tsx        # Home page
│   ├── styles/
│   │   └── index.css       # Global styles
│   ├── App.tsx             # Main app
│   └── main.tsx            # Entry point
├── index.html
├── package.json
├── tailwind.config.js
├── tsconfig.json
└── vite.config.ts
```

## Sections

1. **Hero** - Main value proposition with stats
2. **Features** - 8 key features in a grid
3. **Products** - Training, Inference, Fine-tuning cards + GPU showcase
4. **Testimonials** - Customer quotes with logos
5. **Pricing** - Starter, Pro, Enterprise tiers with comparison table
6. **CTA** - Final call-to-action
7. **Footer** - Links and social

## Design System

### Colors

- **Primary (Accent)**: `#00FF94` - Bright green for CTAs
- **Background**: `#0A0A0B` - Near black
- **Text**: White with opacity variants

### Typography

- **Font**: Inter (Google Fonts)
- **Headings**: Bold, tracking-tight
- **Body**: Regular weight, 60% opacity

## Deployment

The site can be deployed to:
- Vercel (recommended)
- Netlify
- Cloudflare Pages
- AWS S3 + CloudFront

```bash
# Build for production
npm run build

# Preview locally
npm run preview
```
