-include .env
export

.PHONY: build test live-check register-webhook run-receiver test-all

build:
	pnpm install && pnpm build

test:
	pnpm install && pnpm test

live-check:
	INLET_API_KEY="inlet_sandbox_182c6e25b62af5286ad948faad441ddd" \
	INLET_BASE_URL="http://localhost:8080" \
	pnpm exec tsx examples/sandbox-quickstart.ts

register-webhook:
	INLET_API_KEY="inlet_sandbox_182c6e25b62af5286ad948faad441ddd" \
	INLET_BASE_URL="http://localhost:8080" \
	pnpm exec tsx examples/register-webhook.ts "$(URL)"

run-receiver:
	INLET_WEBHOOK_SECRET="$(SECRET)" PORT=3005 pnpm exec tsx examples/webhook-express.ts

test-all:
	INLET_API_KEY="inlet_sandbox_182c6e25b62af5286ad948faad441ddd" \
	INLET_BASE_URL="http://localhost:8080" \
	SECRET="$(SECRET)" \
	pnpm exec tsx examples/test-all-functions.ts
