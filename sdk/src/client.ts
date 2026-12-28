import { InletApiError } from "./errors.js";
import type {
  CreateDepositRouteParams,
  DepositRoute,
  FoundDeposit,
  ListTransfersParams,
  Transfer,
  TransferProof,
  Wallet,
  WebhookEndpoint,
} from "./types.js";

export interface InletClientOptions {
  /** Raw API key (inlet_sandbox_… / inlet_live_…). Sent as a Bearer token. */
  apiKey: string;
  /** Defaults to the hosted API; point at your deployment or sandbox. */
  baseUrl?: string;
  /** Injectable fetch for tests/polyfills. */
  fetch?: typeof fetch;
}

interface RequestOpts {
  query?: Record<string, string | undefined>;
  body?: unknown;
}

/** snake_case -> camelCase, single segment. "created_at" -> "createdAt". */
function toCamel(key: string): string {
  return key.replace(/_([a-z0-9])/g, (_, c) => c.toUpperCase());
}

/**
 * Recursively rewrites object keys from the API's snake_case wire format
 * (matching this project's schema/webhook-payload convention, see
 * IMPLEMENTATION.md §8) into the camelCase this SDK's types declare.
 * Values are never touched — amount_raw stays a decimal string, not a
 * number, since it can exceed Number safety (see amounts.ts).
 */
function snakeToCamelDeep(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(snakeToCamelDeep);
  if (value !== null && typeof value === "object") {
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(value as Record<string, unknown>)) {
      out[toCamel(k)] = snakeToCamelDeep(v);
    }
    return out;
  }
  return value;
}

export class InletClient {
  private readonly apiKey: string;
  private readonly baseUrl: string;
  private readonly fetchImpl: typeof fetch;

  constructor(opts: InletClientOptions) {
    if (!opts.apiKey) throw new Error("InletClient: apiKey is required");
    this.apiKey = opts.apiKey;
    const envBaseUrl =
      typeof process !== "undefined" && process?.env
        ? process.env.INLET_BASE_URL
        : undefined;
    this.baseUrl = (opts.baseUrl ?? envBaseUrl ?? "https://api.inlet.example").replace(
      /\/+$/,
      "",
    );
    this.fetchImpl = opts.fetch ?? fetch;
  }

  private async request<T>(
    method: string,
    path: string,
    opts: RequestOpts = {},
  ): Promise<T> {
    const url = new URL(this.baseUrl + path);
    for (const [k, v] of Object.entries(opts.query ?? {})) {
      if (v !== undefined) url.searchParams.set(k, v);
    }
    const res = await this.fetchImpl(url.toString(), {
      method,
      headers: {
        Authorization: `Bearer ${this.apiKey}`,
        ...(opts.body !== undefined
          ? { "Content-Type": "application/json" }
          : {}),
      },
      body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
    });
    const requestId = res.headers.get("x-request-id") ?? undefined;
    if (!res.ok) {
      let message = `HTTP ${res.status}`;
      let body: unknown;
      try {
        body = await res.json();
        const err = (body as { error?: string }).error;
        if (err) message = err;
      } catch {
        /* non-JSON error body */
      }
      throw new InletApiError(res.status, message, requestId, body);
    }
    if (res.status === 204) return undefined as T;
    const json = await res.json();
    return snakeToCamelDeep(json) as T;
  }

  readonly wallets = {
    create: (body: { label?: string } = {}): Promise<Wallet> =>
      this.request("POST", "/v1/wallets", { body }),
    get: (id: string): Promise<Wallet> =>
      this.request("GET", `/v1/wallets/${encodeURIComponent(id)}`),
  };

  readonly depositRoutes = {
    create: (
      walletId: string,
      body: CreateDepositRouteParams = {},
    ): Promise<DepositRoute> =>
      this.request(
        "POST",
        `/v1/wallets/${encodeURIComponent(walletId)}/deposit-routes`,
        { body: { chain: body.chain ?? "stellar" } },
      ),
    get: (id: string): Promise<DepositRoute> =>
      this.request("GET", `/v1/deposit-routes/${encodeURIComponent(id)}`),
    deactivate: (id: string): Promise<void> =>
      this.request("DELETE", `/v1/deposit-routes/${encodeURIComponent(id)}`),
  };

  readonly transfers = {
    list: async (
      params: ListTransfersParams = {},
    ): Promise<{ items: Transfer[]; data?: Transfer[] }> => {
      const res = await this.request<{ items?: Transfer[]; data?: Transfer[] }>(
        "GET",
        "/v1/transfers",
        {
          query: {
            wallet_id: params.walletId,
            status: params.status,
            memo: params.memo,
            limit: params.limit !== undefined ? String(params.limit) : undefined,
            offset: params.offset !== undefined ? String(params.offset) : undefined,
          },
        },
      );
      const items = res.items ?? res.data ?? [];
      const out: { items: Transfer[]; data?: Transfer[] } = { items };
      if (res.data !== undefined) {
        out.data = items;
      }
      return out;
    },
    get: async (id: string): Promise<Transfer> => {
      const res = await this.request<Transfer | { data: Transfer }>(
        "GET",
        `/v1/transfers/${encodeURIComponent(id)}`,
      );
      if (res && typeof res === "object" && "data" in res && res.data) {
        return res.data;
      }
      return res as Transfer;
    },
    proof: (id: string): Promise<TransferProof> =>
      this.request("GET", `/v1/transfers/${encodeURIComponent(id)}/proof`),
  };

  readonly deposits = {
    /**
     * Looks a transaction up on-chain and records any deposit Inlet missed.
     * Safe to repeat. Throws a 404 InletApiError if it holds no deposit of yours.
     */
    find: async (txHash: string): Promise<FoundDeposit> => {
      const res = await this.request<{
        status: FoundDeposit["status"];
        data: Transfer[];
      }>("POST", "/v1/deposits/find", {
        body: { chain: "stellar", tx_hash: txHash },
      });
      return { status: res.status, transfers: res.data };
    },
  };

  readonly webhookEndpoints = {
    create: (body: { url: string }): Promise<WebhookEndpoint> =>
      this.request("POST", "/v1/webhook-endpoints", { body }),
    deactivate: (id: string): Promise<void> =>
      this.request("DELETE", `/v1/webhook-endpoints/${encodeURIComponent(id)}`),
  };
}
