# Build from web/: docker build -f apps/docs/Dockerfile .
FROM node:22-alpine AS builder
WORKDIR /src
COPY . .
RUN corepack enable && pnpm install --frozen-lockfile --filter @inlet/docs...
RUN STANDALONE=1 pnpm --filter @inlet/docs build

FROM node:22-alpine
WORKDIR /app
ENV NODE_ENV=production HOSTNAME=0.0.0.0 PORT=3000
COPY --from=builder /src/apps/docs/.next/standalone ./
COPY --from=builder /src/apps/docs/.next/static ./apps/docs/.next/static
USER node
CMD ["node", "apps/docs/server.js"]
