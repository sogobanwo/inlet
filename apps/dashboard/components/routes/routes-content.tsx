"use client";

import { useState } from "react";
import { useEnv } from "@/components/providers/env-provider";
import { Btn, Field, PageHeader } from "@/components/ui/kit";
import { CopyButton } from "@/components/ui/copy-button";
import { StatusPill } from "@/components/ui/status-pill";
import { Dialog } from "@/components/ui/dialog";
import { getData, generated } from "@/lib/data";
import { middleTruncate } from "@/lib/format";
import type { DepositRoute } from "@/lib/types";

export function RoutesContent() {
  const { env } = useEnv();
  const { routes, wallets } = getData(env);
  const [creating, setCreating] = useState(false);
  const [walletId, setWalletId] = useState(wallets[0].id);
  const [created, setCreated] = useState<DepositRoute | null>(null);

  const submitCreate = () => {
    const wallet = wallets.find((w) => w.id === walletId) ?? wallets[0];
    setCreated(generated.route(env, wallet));
    setCreating(false);
  };

  return (
    <>
      <PageHeader
        title="Deposit routes"
        sub="One funding address, attributed per memo. Show each assigned memo to your user verbatim."
        action={<Btn onClick={() => setCreating(true)}>+ Create route</Btn>}
      />

      {created && <CreatedArtifact route={created} onDismiss={() => setCreated(null)} />}

      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className="grid grid-cols-[1.2fr_0.8fr_1.4fr_1fr_0.8fr_0.9fr] gap-3 border-b border-hair px-4 py-[11px]">
          <div className="th-label">Memo</div>
          <div className="th-label">Type</div>
          <div className="th-label">Address</div>
          <div className="th-label">Wallet</div>
          <div className="th-label">Status</div>
          <div className="th-label">Created</div>
        </div>
        {routes.map((r) => (
          <div
            key={r.id}
            className="grid grid-cols-[1.2fr_0.8fr_1.4fr_1fr_0.8fr_0.9fr] items-center gap-3 border-b border-hair px-4 py-[13px] transition-colors last:border-b-0 hover:bg-[var(--hover)]"
          >
            <span className="flex items-center gap-2">
              <span className="font-mono text-[0.8125rem] tabular-nums text-primary">{r.memo}</span>
              <CopyButton value={r.memo} />
            </span>
            <span>
              <span className="rounded-md border border-hair px-[7px] py-0.5 text-xs text-muted">
                {r.memoType}
              </span>
            </span>
            <span className="flex items-center gap-2">
              <span className="font-mono text-[0.8125rem] tabular-nums text-ink">
                {middleTruncate(r.address)}
              </span>
              <CopyButton value={r.address} />
            </span>
            <span className="text-muted">{r.walletLabel}</span>
            <StatusPill status={r.active ? "active" : "inactive"} />
            <span className="font-mono text-[0.8125rem] text-muted">{r.createdAt}</span>
          </div>
        ))}
      </div>
      <div className="text-[0.8125rem] text-muted">
        Deactivating a route stops new attributions. Routes with history are never hard-deleted, so
        past transfers stay provable.
      </div>

      <Dialog
        open={creating}
        onClose={() => setCreating(false)}
        title="Create deposit route"
        sub="Pick a wallet. Inlet assigns the memo automatically."
      >
        <div className="mb-5">
          <Field label="Wallet">
            <select
              value={walletId}
              onChange={(e) => setWalletId(e.target.value)}
              className="rounded-[10px] border border-line bg-surface px-[13px] py-[11px] text-[0.9375rem] text-ink outline-none focus:border-primary"
            >
              {wallets.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.label}
                </option>
              ))}
            </select>
          </Field>
        </div>
        <div className="flex justify-end gap-2.5">
          <Btn variant="secondary" onClick={() => setCreating(false)}>
            Cancel
          </Btn>
          <Btn onClick={submitCreate}>Create route</Btn>
        </div>
      </Dialog>
    </>
  );
}

function CreatedArtifact({ route, onDismiss }: { route: DepositRoute; onDismiss: () => void }) {
  return (
    <div className="flex flex-wrap items-center gap-6 rounded-[14px] border border-primary-line bg-primary-soft p-[22px]">
      <div className="min-w-[220px] flex-1">
        <div className="th-label mb-2 text-primary">Route created</div>
        <div className="mb-1 text-[0.9375rem] font-semibold text-ink">
          Show this memo to your user, exactly as written
        </div>
        <div className="text-[0.8125rem] leading-snug text-muted">
          The deposit must include this memo or Inlet cannot attribute it. Inlet assigns the memo,
          your user never invents one.
        </div>
      </div>
      <div className="flex flex-wrap items-stretch gap-3.5">
        <div className="min-w-[200px] rounded-xl border border-line bg-bg px-4 py-3.5">
          <div className="th-label mb-2">Memo</div>
          <div className="flex items-center gap-2">
            <span className="font-mono text-xl font-medium text-primary">{route.memo}</span>
            <CopyButton value={route.memo} />
          </div>
        </div>
        <div className="min-w-[240px] rounded-xl border border-line bg-bg px-4 py-3.5">
          <div className="th-label mb-2">Funding address</div>
          <div className="flex items-center gap-2">
            <span className="font-mono text-[0.8125rem] tabular-nums text-ink">
              {middleTruncate(route.address)}
            </span>
            <CopyButton value={route.address} />
          </div>
        </div>
        <div className="flex w-[76px] items-center justify-center rounded-xl border border-line bg-bg text-center text-[0.6875rem] text-muted">
          QR
          <br />
          slot
        </div>
      </div>
      <button
        type="button"
        title="Dismiss"
        onClick={onDismiss}
        className="cursor-pointer border-none bg-transparent text-[0.8125rem] text-muted"
      >
        ✕
      </button>
    </div>
  );
}
