# Inlet Web

Frontends for Inlet, the chain-agnostic wallet infrastructure platform. A pnpm
workspace monorepo holding three Next.js apps and one shared brand package.

## Layout

```
apps/
  marketing/    Public marketing site (inlet.thecodedcoder.xyz): landing, product, developers,
                security, pricing, company, blog, legal
  dashboard/    Customer dashboard: wallets, deposit routes, transfers, proofs,
                webhooks, API keys, settings
  console/      Staff console, served at /staff (separate sign-in)
packages/
  brand/        @inlet/brand: fonts, design tokens, wordmark and icon primitives
                shared by all three apps
```

## Stack

Next.js 16 (App Router) · Tailwind CSS v4 · shadcn/ui · Framer Motion · GSAP
(marketing scroll effects) · TanStack Query + Table · Recharts · next-themes.
Fonts: Instrument Serif (display), Schibsted Grotesk (UI), Spline Sans Mono
(on-chain values), Jost (wordmark). All self-hosted via `next/font`.

## Develop

```
pnpm install
pnpm dev:marketing     # or dev:dashboard / dev:console
```

## Build and lint

```
pnpm build             # builds all three apps
pnpm lint              # lints all three apps
```

## Backend

The Inlet backend (Go services, database schema, `inlet-stellar`) lives in a
separate repository. These apps talk to it over its HTTP API; the marketing
code samples reference `inlet-stellar` for integrators.
