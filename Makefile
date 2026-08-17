-include .env
export

.PHONY: build test

build:
	pnpm install && pnpm build

test:
	pnpm install && pnpm test

live-check:
	RAW_KEY="inlet_sandbox_e9b498bd341becdbec9cdb921cad1b0f" npx tsx scratch/live-check.ts

live-check1:
	RAW_KEY="inlet_sandbox_e9b498bd341becdbec9cdb921cad1b0f" \
	OTHER_RAW_KEY="inlet_sandbox_152734a8dfb4f645b2d24bf8ca72577b" \
	npx tsx scratch/live-check.ts

