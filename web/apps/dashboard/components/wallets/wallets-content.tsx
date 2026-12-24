"use client";

import { useState } from "react";
import { useEnv } from "@/components/providers/env-provider";
import { Btn, Field, PageHeader, inputClass } from "@/components/ui/kit";
import { CopyButton } from "@/components/ui/copy-button";
import { Dialog } from "@/components/ui/dialog";
import { useToast } from "@/components/providers/toast-provider";
import { getData } from "@/lib/data";
import { middleTruncate } from "@/lib/format";
import type { Wallet } from "@/lib/types";
import { WalletDetail } from "./wallet-detail";

export function WalletsContent() {
  const { env } = useEnv();
  const toast = useToast();
  const { wallets } = getData(env);
  const [selected, setSelected] = useState<Wallet>(wallets[0]);
  const [creating, setCreating] = useState(false);
  const [label, setLabel] = useState("");

  return (
    <>
      <PageHeader
        title="Wallets"
        sub="Funding addresses that receive deposits across chains."
        action={<Btn onClick={() => setCreating(true)}>+ Create wallet</Btn>}
      />

      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className="grid grid-cols-[1.4fr_1.6fr_0.6fr_1fr_24px] gap-3 border-b border-hair px-4 py-[11px]">
          <div className="th-label">Label</div>
          <div className="th-label">Wallet ID</div>
          <div className="th-label text-right">Routes</div>
          <div className="th-label">Created</div>
          <div />
        </div>
        {wallets.map((w) => (
          <button
            key={w.id}
            type="button"
            onClick={() => setSelected(w)}
            className="grid w-full grid-cols-[1.4fr_1.6fr_0.6fr_1fr_24px] items-center gap-3 border-b border-hair px-4 py-[13px] text-left transition-colors last:border-b-0 hover:bg-[var(--hover)]"
          >
            <span className="font-medium text-ink">{w.label}</span>
            <span className="flex items-center gap-2">
              <span className="font-mono text-[0.8125rem] tabular-nums text-ink">
                {middleTruncate(w.id, 8, 4)}
              </span>
              <CopyButton value={w.id} />
            </span>
            <span className="text-right font-mono text-[0.8125rem] tabular-nums text-muted">
              {w.routeCount}
            </span>
            <span className="font-mono text-[0.8125rem] text-muted">{w.createdAt}</span>
            <span className="text-muted">›</span>
          </button>
        ))}
      </div>

      <div className="mt-2 flex items-center gap-3">
        <span className="th-label">Wallet detail</span>
        <div className="h-px flex-1 bg-hair" />
      </div>
      <WalletDetail wallet={selected} />

      <Dialog
        open={creating}
        onClose={() => setCreating(false)}
        title="Create wallet"
        sub="Give it a label your team will recognize. You can add deposit routes next."
      >
        <div className="mb-5">
          <Field label="Label">
            <input
              value={label}
              onChange={(e) => setLabel(e.target.value)}
              placeholder="e.g. Stellar payouts"
              className={inputClass}
            />
          </Field>
        </div>
        <div className="flex justify-end gap-2.5">
          <Btn variant="secondary" onClick={() => setCreating(false)}>
            Cancel
          </Btn>
          <Btn
            onClick={() => {
              setCreating(false);
              setLabel("");
              toast("Wallet created");
            }}
          >
            Create wallet
          </Btn>
        </div>
      </Dialog>
    </>
  );
}
