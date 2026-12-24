"use client";

import { useState } from "react";
import { TransferDrawer } from "@/components/transfers/transfer-drawer";
import { ExplorerLink } from "@/components/verify/verify-panel";
import { Card, PageHeader } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { StatusPill } from "@/components/ui/status-pill";
import { Mono } from "@/components/ui/table";
import { useProofBatches, useTransfer } from "@/lib/api";
import { formatAmount, formatDate, middleTruncate } from "@/lib/format";
import { stellar } from "@/lib/stellar";
import type { ProofBatch } from "@/lib/types";

export function ProofsContent() {
  const batches = useProofBatches();

  return (
    <>
      <PageHeader
        title="Proofs"
        sub={`Deposits are grouped into batches, and each batch's fingerprint is published on ${stellar.networkName}. Anyone can then check a deposit against it.`}
      />
      <QueryState
        query={batches}
        empty={{
          title: "No batches yet",
          body: "Your confirmed deposits join the next batch.",
        }}
      >
        {(rows) => rows.map((b) => <Batch key={b.id} batch={b} />)}
      </QueryState>
    </>
  );
}

function Batch({ batch: b }: { batch: ProofBatch }) {
  const date = b.anchored_at ?? b.closed_at;
  const others = b.tx_count - b.transfer_ids.length;
  return (
    <Card className="overflow-hidden">
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2 border-b border-hair px-5 py-4 text-[0.8125rem] text-muted">
        <StatusPill status={b.anchor_contract ? "anchored" : "pending"} />
        <Mono>{middleTruncate(b.merkle_root, 8, 6)}</Mono>
        {b.anchor_tx_hash && (
          <span>
            Published in <ExplorerLink kind="tx" id={b.anchor_tx_hash} />
          </span>
        )}
        {b.anchor_contract && (
          <span>
            Contract <ExplorerLink kind="contract" id={b.anchor_contract} />
          </span>
        )}
        {date && <span className="ml-auto">{formatDate(date)}</span>}
      </div>
      {b.transfer_ids.map((id) => (
        <BatchTransfer key={id} id={id} />
      ))}
      {others > 0 && (
        <p className="px-5 py-3 text-[0.8125rem] text-muted">
          Plus {others} {others === 1 ? "deposit" : "deposits"} belonging to other customers.
        </p>
      )}
    </Card>
  );
}

function BatchTransfer({ id }: { id: string }) {
  const [open, setOpen] = useState(false);
  const { data: t, error } = useTransfer(id);
  if (!t) {
    return (
      <p className="border-b border-hair px-5 py-[11px] text-[0.8125rem] text-muted">
        {error ? error.message : "Loading…"}
      </p>
    );
  }
  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex w-full cursor-pointer flex-wrap items-center gap-x-5 gap-y-1 border-b border-hair px-5 py-[11px] text-left transition-colors last:border-b-0 hover:bg-[var(--hover)]"
      >
        <Mono>{middleTruncate(t.tx_hash)}</Mono>
        <Mono className="text-muted">memo {t.memo ?? "—"}</Mono>
        <Mono>
          {formatAmount(t.amount_raw, t.asset_decimals)} {t.asset_symbol}
        </Mono>
        <span className="ml-auto text-[0.8125rem] font-medium text-primary">Verify</span>
      </button>
      {open && <TransferDrawer transfer={t} onClose={() => setOpen(false)} />}
    </>
  );
}
