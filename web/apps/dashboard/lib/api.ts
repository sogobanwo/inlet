"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type {
  DepositRoute,
  FoundDeposit,
  ProofBatch,
  Transfer,
  TransferProof,
  TransferStatus,
  Wallet,
  WebhookEndpoint,
  WebhookEvent,
} from "./types";

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
  }
}

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`/api/inlet/${path}`, init);
  if (res.status === 401) window.location.assign("/signin");
  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { error?: string } | null;
    throw new ApiError(res.status, body?.error ?? "Something went wrong. Try again.");
  }
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

const list = async <T>(path: string) => (await call<{ data: T[] }>(path)).data;

// Deposits arrive on their own, so the lists that show them refresh themselves.
const LIVE = { refetchInterval: 10_000 };

export const PAGE_SIZE = 50;

export function useTransfers(
  filter: { status?: TransferStatus; memo?: string; page?: number; limit?: number } = {},
) {
  const { status, memo, page = 0, limit = PAGE_SIZE } = filter;
  const query = new URLSearchParams({ limit: String(limit), offset: String(page * limit) });
  if (status) query.set("status", status);
  if (memo) query.set("memo", memo);
  return useQuery({
    queryKey: ["transfers", query.toString()],
    queryFn: () => list<Transfer>(`transfers?${query}`),
    placeholderData: keepPreviousData,
    ...LIVE,
  });
}

export function useTransfer(id: string) {
  return useQuery({
    queryKey: ["transfer", id],
    queryFn: async () => (await call<{ data: Transfer }>(`transfers/${id}`)).data,
  });
}

/** null while the transfer waits for its batch (the API answers 409). */
export function useProof(id: string) {
  return useQuery({
    queryKey: ["proof", id],
    queryFn: () =>
      call<TransferProof>(`transfers/${id}/proof`).catch((e) => {
        if (e instanceof ApiError && e.status === 409) return null;
        throw e;
      }),
    refetchInterval: (q) => (q.state.data?.anchorContract ? false : LIVE.refetchInterval),
  });
}

export interface Volume {
  symbol: string;
  decimals: number;
  transfers_24h: number;
  volume_raw_24h: string;
}

export const useVolume = () =>
  useQuery({
    queryKey: ["volume"],
    queryFn: async () => (await call<{ items: Volume[] }>("analytics/volume")).items,
    ...LIVE,
  });
export const useProofBatches = () =>
  useQuery({ queryKey: ["batches"], queryFn: () => list<ProofBatch>("proof-batches"), ...LIVE });
export const useWallets = () =>
  useQuery({ queryKey: ["wallets"], queryFn: () => list<Wallet>("wallets") });

export type RouteRow = DepositRoute & { wallet_label: string };

/** Every wallet's routes in one list, newest first. */
export const useRoutes = () =>
  useQuery({
    queryKey: ["wallets"],
    queryFn: () => list<Wallet>("wallets"),
    select: (wallets): RouteRow[] =>
      wallets
        .flatMap((w) => w.deposit_routes.map((r) => ({ ...r, wallet_label: w.label || "Unnamed" })))
        .sort((a, b) => b.created_at.localeCompare(a.created_at)),
  });
export const useWebhookEndpoints = () =>
  useQuery({ queryKey: ["endpoints"], queryFn: () => list<WebhookEndpoint>("webhook-endpoints") });
export const useWebhookEvents = () =>
  useQuery({ queryKey: ["events"], queryFn: () => list<WebhookEvent>("webhook-events"), ...LIVE });

function useWrite<In, Out>(refresh: string, fn: (input: In) => Promise<Out>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => client.invalidateQueries({ queryKey: [refresh] }),
  });
}

const post = <T>(path: string, body: unknown) =>
  call<T>(path, { method: "POST", body: JSON.stringify(body) });

export const useFindDeposit = () =>
  useWrite("transfers", (hash: string) =>
    post<FoundDeposit>("deposits/find", { chain: "stellar", tx_hash: hash }),
  );
export const useCreateWallet = () =>
  useWrite("wallets", (label: string) => post<Wallet>("wallets", { label }));
export const useCreateRoute = () =>
  useWrite("wallets", (walletId: string) =>
    post<Pick<DepositRoute, "id" | "address" | "memo" | "memo_type">>(
      `wallets/${walletId}/deposit-routes`,
      { chain: "stellar" },
    ),
  );
export const useDeactivateRoute = () =>
  useWrite("wallets", (id: string) => call<void>(`deposit-routes/${id}`, { method: "DELETE" }));
export const useCreateEndpoint = () =>
  useWrite("endpoints", (url: string) =>
    post<{ id: string; signing_secret: string }>("webhook-endpoints", { url }),
  );
export const useDeactivateEndpoint = () =>
  useWrite("endpoints", (id: string) => call<void>(`webhook-endpoints/${id}`, { method: "DELETE" }));
