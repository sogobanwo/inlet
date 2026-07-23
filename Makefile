-include .env
export

.PHONY: build test

build:
	pnpm install && pnpm build

test:
	pnpm install && pnpm test

live-check:
	RAW_KEY="inlet_sandbox_2e1f5d5ae1471bccb6a4b4f2efb4ac68" npx tsx scratch/live-check.ts

live-check1:
	RAW_KEY="inlet_sandbox_8970e2f420ce855f775763317691d2ad" \
	OTHER_RAW_KEY="inlet_sandbox_152734a8dfb4f645b2d24bf8ca72577b" \
	npx tsx scratch/live-check.ts

