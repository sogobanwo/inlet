"use client";

import { useMemo } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type {
  Address,
  ApiKey,
  AuditEntry,
  ChainHealth,
  Customer,
  KycStatus,
  Member,
  Role,
  Route,
  Token,
  Transfer,
  Unmatched,
  WebhookHealth,
} from "./types";

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`/staff/api/admin/${path}`, init);
  if (res.status === 401) window.location.assign("/staff/signin");
  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { error?: string } | null;
    throw new Error(
      res.status === 403 ? "Your role can't do this." : (body?.error ?? "Something went wrong. Try again."),
    );
  }
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

const post = <T = void>(path: string, body: unknown = {}) =>
  call<T>(path, { method: "POST", body: JSON.stringify(body) });
const remove = (path: string) => call<void>(path, { method: "DELETE" });

/** Lists refresh themselves: deposits and faults arrive on their own. */
const useList = <T>(path: string) =>
  useQuery({
    queryKey: [path],
    queryFn: () => call<T[]>(path),
    placeholderData: keepPreviousData,
    refetchInterval: 10_000,
  });

const NETWORK = "stellar";
export const PAGE_SIZE = 50;

export function useTransfers(filter: { q?: string; status?: string; page?: number; limit?: number }) {
  const { q, status, page = 0, limit = PAGE_SIZE } = filter;
  const query = new URLSearchParams({ limit: String(limit), offset: String(page * limit) });
  if (q) query.set("q", q);
  if (status) query.set("status", status);
  return useList<Transfer>(`transfers?${query}`);
}

export const useUnmatched = () => useList<Unmatched>("reconciliation-queue");
export const useRoutesFor = (transferId: string, q: string) =>
  useList<Route>(`transfers/${transferId}/routes?${new URLSearchParams({ q })}`);
// The database also knows networks Inlet doesn't run on yet. Leave them out.
export function useTokens() {
  const tokens = useList<Token>("assets");
  const data = useMemo(() => tokens.data?.filter((t) => t.chain === NETWORK), [tokens.data]);
  return { ...tokens, data } as typeof tokens;
}
export const useCustomers = (page: number) =>
  useList<Customer>(`customers?limit=${PAGE_SIZE}&offset=${page * PAGE_SIZE}`);
export const useApiKeys = (customerId: string) => useList<ApiKey>(`customers/${customerId}/api-keys`);
export const useAddresses = () => useList<Address>("monitored-accounts");
export function useChains() {
  const chains = useList<ChainHealth>("chain-health");
  const data = useMemo(() => chains.data?.filter((c) => c.name === NETWORK), [chains.data]);
  return { ...chains, data } as typeof chains;
}
export const useWebhookHealth = () => useList<WebhookHealth>("webhook-health");
export const useAudit = (page: number) =>
  useList<AuditEntry>(`audit?limit=${PAGE_SIZE}&offset=${page * PAGE_SIZE}`);
export const useTeam = () => useList<Member>("staff");

/** One staff action can change several lists, so all of them reload. */
function useAction<In, Out>(mutationFn: (input: In) => Promise<Out>) {
  const client = useQueryClient();
  // onSettled: a failed second step may still have changed something.
  return useMutation({ mutationFn, onSettled: () => client.invalidateQueries() });
}

/** Closing a deposit needs a case, which is where Inlet keeps who decided what. */
const caseFor = async (item: Unmatched) =>
  item.case_id ??
  (await post<{ id: string }>("reconciliation-cases", { transaction_id: item.transaction_id })).id;

export const useCredit = () =>
  useAction(async ({ item, routeId }: { item: Unmatched; routeId: string }) =>
    post(`reconciliation-cases/${await caseFor(item)}/resolve`, { deposit_route_id: routeId }),
  );
export const useWriteOff = () =>
  useAction(async ({ item, note }: { item: Unmatched; note: string }) =>
    post(`reconciliation-cases/${await caseFor(item)}/write-off`, { note }),
  );
export const useSetTokenApproval = () =>
  useAction(({ id, approved }: { id: string; approved: boolean }) =>
    post(`assets/${id}/${approved ? "approve" : "withdraw-approval"}`),
  );
export const useCreateCustomer = () =>
  useAction((input: { email: string; org_name: string }) => post<{ id: string }>("customers", input));
export const useSetKyc = () =>
  useAction(({ id, ...body }: { id: string; status: KycStatus; note: string }) =>
    post(`customers/${id}/kyc-status`, body),
  );
export const useCreateKey = () =>
  useAction((input: { user_id: string; environment: ApiKey["environment"] }) =>
    post<{ key: string }>("api-keys", input),
  );
export const useCreateOwnerLink = () =>
  useAction((id: string) => post<{ token: string; email: string; expires_at: string }>(`customers/${id}/owner-link`));
export const useRevokeKey = () => useAction((id: string) => remove(`api-keys/${id}`));
export const useAddAddress = () =>
  useAction((input: { chain_id: string; address: string }) => post("monitored-accounts", input));
export const useStopAddress = () => useAction((id: string) => remove(`monitored-accounts/${id}`));
export const useHaltChain = () =>
  useAction(({ id, reason }: { id: string; reason: string }) => post(`chains/${id}/halt`, { reason }));
export const useResumeChain = () => useAction((id: string) => post(`chains/${id}/resume`));
export const useAddMember = () =>
  useAction((input: { email: string; display_name: string; role: Role }) =>
    post<{ password: string }>("staff", input),
  );
export const useRemoveMember = () => useAction((id: string) => remove(`staff/${id}`));
