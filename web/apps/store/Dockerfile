# Build from the repo root: docker build -f web/apps/store/Dockerfile .
FROM node:22-alpine AS builder
WORKDIR /src
COPY sdk ./sdk
COPY web ./web
WORKDIR /src/web
RUN corepack enable && pnpm --dir ../sdk install --frozen-lockfile && pnpm --dir ../sdk build
RUN pnpm install --frozen-lockfile --filter @inlet/store...
RUN STANDALONE=1 pnpm --filter @inlet/store build

FROM node:22-alpine
WORKDIR /app
ENV NODE_ENV=production HOSTNAME=0.0.0.0 PORT=3000 SHOP_DATA_FILE=/data/shop.json
COPY --from=builder /src/web/apps/store/.next/standalone ./
COPY --from=builder /src/web/apps/store/.next/static ./web/apps/store/.next/static
RUN mkdir /data && chown node /data
USER node
CMD ["node", "web/apps/store/server.js"]
