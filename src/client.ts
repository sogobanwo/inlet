import { InletApiError } from "./errors.js";
import type {
  DepositRoute,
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

export class InletClient {
  private readonly apiKey: string;
  private readonly baseUrl: string;
  private readonly fetchImpl: typeof fetch;

  constructor(opts: InletClientOptions) {
    if (!opts.apiKey) throw new Error("InletClient: apiKey is required");
    this.apiKey = opts.apiKey;
    this.baseUrl = (opts.baseUrl ?? "https://api.inlet.example").replace(/\/+$/, "");
    this.fetchImpl = opts.fetch ?? fetch;
  }

  private async request<T>(method: string, path: string, opts: RequestOpts = {}): Promise<T> {
    const url = new URL(this.baseUrl + path);
    for (const [k, v] of Object.entries(opts.query ?? {})) {
      if (v !== undefined) url.searchParams.set(k, v);
    }
    const res = await this.fetchImpl(url.toString(), {
      method,
      headers: {
        Authorization: `Bearer ${this.apiKey}`,
        ...(opts.body !== undefined ? { "Content-Type": "application/json" } : {}),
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
    return (await res.json()) as T;
  }

  readonly wallets = {
    create: (body: { label?: string }): Promise<Wallet> =>
      this.request("POST", "/v1/wallets", { body }),
    get: (id: string): Promise<Wallet> =>
      this.request("GET", `/v1/wallets/${encodeURIComponent(id)}`),
  };

  readonly depositRoutes = {
    /** Memo is PLATFORM-assigned (FR-RTE-4) — the response tells the user what to send. */
    create: (walletId: string, body: Record<string, never> = {}): Promise<DepositRoute> =>
      this.request("POST", `/v1/wallets/${encodeURIComponent(walletId)}/deposit-routes`, { body }),
    get: (id: string): Promise<DepositRoute> =>
      this.request("GET", `/v1/deposit-routes/${encodeURIComponent(id)}`),
    /** Deactivates — routes with history are never hard-deleted (FR-RTE-6). */
    deactivate: (id: string): Promise<void> =>
      this.request("DELETE", `/v1/deposit-routes/${encodeURIComponent(id)}`),
  };

  readonly transfers = {
    list: (params: ListTransfersParams = {}): Promise<{ items: Transfer[] }> =>
      this.request("GET", "/v1/transfers", {
        query: { wallet_id: params.walletId, status: params.status, memo: params.memo },
      }),
    get: (id: string): Promise<Transfer> =>
      this.request("GET", `/v1/transfers/${encodeURIComponent(id)}`),
    proof: (id: string): Promise<TransferProof> =>
      this.request("GET", `/v1/transfers/${encodeURIComponent(id)}/proof`),
  };

  readonly webhookEndpoints = {
    /** signingSecret is returned ONCE — persist it immediately. */
    create: (body: { url: string }): Promise<WebhookEndpoint> =>
      this.request("POST", "/v1/webhook-endpoints", { body }),
    deactivate: (id: string): Promise<void> =>
      this.request("DELETE", `/v1/webhook-endpoints/${encodeURIComponent(id)}`),
  };
}
