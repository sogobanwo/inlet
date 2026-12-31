# Build from web/: docker build -f apps/marketing/Dockerfile .
FROM node:22-alpine AS builder
WORKDIR /src
COPY . .
RUN corepack enable && pnpm install --frozen-lockfile --filter @inlet/marketing...
RUN STANDALONE=1 pnpm --filter @inlet/marketing build

FROM node:22-alpine
WORKDIR /app
ENV NODE_ENV=production HOSTNAME=0.0.0.0 PORT=3000
COPY --from=builder /src/apps/marketing/.next/standalone ./
COPY --from=builder /src/apps/marketing/.next/static ./apps/marketing/.next/static
USER node
CMD ["node", "apps/marketing/server.js"]
