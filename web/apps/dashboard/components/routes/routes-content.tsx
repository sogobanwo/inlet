"use client";

import { useState } from "react";
import { useEnv } from "@/components/providers/env-provider";
import { useToast } from "@/components/providers/toast-provider";
import { CopyButton } from "@/components/ui/copy-button";
import { FormDialog } from "@/components/ui/form-dialog";
import { Btn, Field, PageHeader, inputClass } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { StatusPill } from "@/components/ui/status-pill";
import { type Column, Mono, Table } from "@/components/ui/table";
import {
  type RouteRow,
  useCreateRoute,
  useDeactivateRoute,
  useRoutes,
  useWallets,
} from "@/lib/api";
import { middleTruncate } from "@/lib/format";

export function RoutesContent() {
  const { readOnly } = useEnv();
  const toast = useToast();
  const wallets = useWallets();
  const routes = useRoutes();
  const create = useCreateRoute();
  const deactivate = useDeactivateRoute();
  const [creating, setCreating] = useState(false);
  const [walletId, setWalletId] = useState("");
  const [stopping, setStopping] = useState<RouteRow | null>(null);

  const columns: Column<RouteRow>[] = [
    {
      header: "Memo",
      cell: (r) => (
        <span className="flex items-center gap-2">
          <Mono className="text-primary">{r.memo ?? "—"}</Mono>
          {r.memo && <CopyButton value={r.memo} />}
          {r.memo_type && <span className="text-xs text-muted">{r.memo_type}</span>}
        </span>
      ),
    },
    {
      header: "Address",
      cell: (r) => (
        <span className="flex items-center gap-2">
          <Mono>{middleTruncate(r.address)}</Mono>
          <CopyButton value={r.address} />
        </span>
      ),
    },
    { header: "Wallet", cell: (r) => <span className="text-muted">{r.wallet_label}</span> },
    { header: "Status", cell: (r) => <StatusPill status={r.active ? "active" : "inactive"} /> },
    {
      header: "Action",
      align: "right",
      cell: (r) =>
        r.active && !readOnly ? (
          <button
            type="button"
            onClick={() => {
              deactivate.reset();
              setStopping(r);
            }}
            className="cursor-pointer text-[0.8125rem] text-err hover:underline"
          >
            Deactivate
          </button>
        ) : null,
    },
  ];

  const open = () => {
    create.reset();
    setWalletId(wallets.data?.[0]?.id ?? "");
    setCreating(true);
  };
  const button =
    readOnly || !wallets.data?.length ? undefined : <Btn onClick={open}>Create route</Btn>;

  return (
    <>
      <PageHeader
        title="Deposit routes"
        sub="Give each payer an address and memo. The memo tells you who a deposit came from."
        action={button}
      />

      {create.data && !creating && (
        <div className="flex flex-wrap items-center gap-6 rounded-[14px] border border-primary-line bg-primary-soft p-[22px]">
          <div className="min-w-[220px] flex-1 text-[0.8125rem] text-muted">
            <div className="mb-1 text-[0.9375rem] font-semibold text-ink">Route created</div>
            Payers must include this exact memo, or the deposit can&apos;t be credited.
          </div>
          <Value label={`Memo (${create.data.memo_type ?? "none"})`} value={create.data.memo ?? "—"} />
          <Value label="Address" value={create.data.address} shown={middleTruncate(create.data.address)} />
          <Btn variant="secondary" onClick={() => create.reset()}>
            Done
          </Btn>
        </div>
      )}

      <QueryState
        query={routes}
        empty={{
          title: "No deposit routes yet",
          body: wallets.data?.length
            ? "Create one to get an address and memo you can share."
            : "Create a wallet first, then add a route to it.",
          action: button,
        }}
      >
        {(list) => <Table columns={columns} rows={list} />}
      </QueryState>

      {creating && (
        <FormDialog
          title="Create deposit route"
          sub="Inlet assigns the memo."
          submitLabel="Create route"
          pending={create.isPending}
          error={create.error}
          onSubmit={() => create.mutate(walletId, { onSuccess: () => setCreating(false) })}
          onClose={() => setCreating(false)}
        >
          <Field label="Wallet">
            <select value={walletId} onChange={(e) => setWalletId(e.target.value)} className={inputClass}>
              {wallets.data?.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.label || `Unnamed (${middleTruncate(w.id, 8, 4)})`}
                </option>
              ))}
            </select>
          </Field>
        </FormDialog>
      )}

      {stopping && (
        <FormDialog
          title="Deactivate this route?"
          sub={`Deposits sent with memo ${stopping.memo ?? "—"} will no longer be credited to ${stopping.wallet_label}. This can't be undone.`}
          submitLabel="Deactivate"
          pending={deactivate.isPending}
          error={deactivate.error}
          onSubmit={() =>
            deactivate.mutate(stopping.id, {
              onSuccess: () => {
                setStopping(null);
                toast("Route deactivated");
              },
            })
          }
          onClose={() => setStopping(null)}
        />
      )}
    </>
  );
}

function Value({ label, value, shown = value }: { label: string; value: string; shown?: string }) {
  return (
    <div className="rounded-xl border border-line bg-bg px-4 py-3">
      <div className="th-label mb-1.5">{label}</div>
      <div className="flex items-center gap-2">
        <Mono className="text-base">{shown}</Mono>
        <CopyButton value={value} />
      </div>
    </div>
  );
}
