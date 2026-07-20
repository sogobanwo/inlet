-include .env
export

.PHONY: build test

build:
	pnpm install && pnpm build

test:
	pnpm install && pnpm test

