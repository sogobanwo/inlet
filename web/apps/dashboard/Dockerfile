# Build from web/: docker build -f apps/dashboard/Dockerfile .
FROM node:22-alpine AS builder
WORKDIR /src
COPY . .
RUN corepack enable && pnpm install --frozen-lockfile --filter @inlet/dashboard...
# Compiled into the pages, so it must be set when building.
ARG NEXT_PUBLIC_PROOF_REGISTRY=
ENV NEXT_PUBLIC_PROOF_REGISTRY=$NEXT_PUBLIC_PROOF_REGISTRY
# Where the landing site runs; it serves every path the dashboard does not have.
ARG MARKETING_URL=
ENV MARKETING_URL=$MARKETING_URL
# Where the demo shop runs, served at /shop.
ARG STORE_URL=
ENV STORE_URL=$STORE_URL
# Where the staff console runs, served at /staff.
ARG CONSOLE_URL=
ENV CONSOLE_URL=$CONSOLE_URL
# Where the docs run, served at /docs.
ARG DOCS_URL=
ENV DOCS_URL=$DOCS_URL
# Where the API runs. Only its customer endpoints are served, at /v1.
ARG PUBLIC_API_URL=
ENV PUBLIC_API_URL=$PUBLIC_API_URL
RUN STANDALONE=1 pnpm --filter @inlet/dashboard build

FROM node:22-alpine
WORKDIR /app
ENV NODE_ENV=production HOSTNAME=0.0.0.0 PORT=3000
COPY --from=builder /src/apps/dashboard/.next/standalone ./
COPY --from=builder /src/apps/dashboard/.next/static ./apps/dashboard/.next/static
USER node
CMD ["node", "apps/dashboard/server.js"]
