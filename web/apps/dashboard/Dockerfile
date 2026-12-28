# Build from web/: docker build -f apps/dashboard/Dockerfile .
FROM node:22-alpine AS builder
WORKDIR /src
COPY . .
RUN corepack enable && pnpm install --frozen-lockfile --filter @inlet/dashboard...
# Compiled into the pages, so it must be set when building.
ARG NEXT_PUBLIC_PROOF_REGISTRY=
ENV NEXT_PUBLIC_PROOF_REGISTRY=$NEXT_PUBLIC_PROOF_REGISTRY
RUN STANDALONE=1 pnpm --filter @inlet/dashboard build

FROM node:22-alpine
WORKDIR /app
ENV NODE_ENV=production HOSTNAME=0.0.0.0 PORT=3000
COPY --from=builder /src/apps/dashboard/.next/standalone ./
COPY --from=builder /src/apps/dashboard/.next/static ./apps/dashboard/.next/static
USER node
CMD ["node", "apps/dashboard/server.js"]
