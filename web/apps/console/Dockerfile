# Build from web/: docker build -f apps/console/Dockerfile .
FROM node:22-alpine AS builder
WORKDIR /src
COPY . .
RUN corepack enable && pnpm install --frozen-lockfile --filter @inlet/console...
RUN STANDALONE=1 pnpm --filter @inlet/console build

FROM node:22-alpine
WORKDIR /app
ENV NODE_ENV=production HOSTNAME=0.0.0.0 PORT=3000
COPY --from=builder /src/apps/console/.next/standalone ./
COPY --from=builder /src/apps/console/.next/static ./apps/console/.next/static
USER node
CMD ["node", "apps/console/server.js"]
