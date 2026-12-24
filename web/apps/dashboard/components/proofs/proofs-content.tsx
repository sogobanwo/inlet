"use client";

import { useState } from "react";
import { useEnv } from "@/components/providers/env-provider";
import { Btn, PageHeader } from "@/components/ui/kit";
import { CopyButton } from "@/components/ui/copy-button";
import { StatusPill } from "@/components/ui/status-pill";
import { useToast } from "@/components/providers/toast-provider";
import { getData } from "@/lib/data";
import { formatAmount, middleTruncate } from "@/lib/format";
import { cn } from "@/lib/utils";

export function ProofsContent() {
  const { env } = useEnv();
  const toast = useToast();
  const { proofBatches } = getData(env);
  const [expanded, setExpanded] = useState<string>(proofBatches[0].root);

  const openBatch = proofBatches.find((b) => b.root === expanded) ?? proofBatches[0];

  return (
    <>
      <PageHeader
        title="Proofs"
        sub="Settlement batches. Each root commits a set of confirmed transfers you can verify yourself."
        action={<Btn variant="secondary" onClick={() => toast("Proofs exported")}>Export all (JSON)</Btn>}
      />

      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className="grid grid-cols-[1.6fr_0.7fr_0.9fr_1fr_80px] gap-3 border-b border-hair px-4 py-[11px]">
          <div className="th-label">Merkle root</div>
          <div className="th-label text-right">Transfers</div>
          <div className="th-label">Anchored</div>
          <div className="th-label">Created</div>
          <div />
        </div>
        {proofBatches.map((b) => {
          const open = b.root === expanded;
          return (
            <button
              key={b.root}
              type="button"
              onClick={() => setExpanded(b.root)}
              className="grid w-full grid-cols-[1.6fr_0.7fr_0.9fr_1fr_80px] items-center gap-3 border-b border-hair px-4 py-[13px] text-left transition-colors last:border-b-0 hover:bg-[var(--hover)]"
            >
              <span className="flex items-center gap-2">
                <span className="font-mono text-[0.8125rem] tabular-nums text-primary">
                  {middleTruncate(b.root, 4, 4)}
                </span>
                <CopyButton value={b.root} />
              </span>
              <span className="text-right font-mono text-[0.8125rem] tabular-nums text-muted">
                {b.transferCount}
              </span>
              <StatusPill status={b.status} />
              <span className="font-mono text-[0.8125rem] text-muted">{b.createdAt}</span>
              <span className={cn("text-right text-[0.8125rem]", open ? "text-primary" : "text-muted")}>
                {open ? "Expanded" : "Expand ›"}
              </span>
            </button>
          );
        })}
      </div>

      <div className="overflow-hidden rounded-[14px] border border-hair bg-surface">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-hair px-5 py-4">
          <div className="flex items-center gap-2.5">
            <span className="text-sm font-semibold text-ink">Batch</span>
            <span className="font-mono text-[0.8125rem] tabular-nums text-primary">
              {middleTruncate(openBatch.root, 4, 4)}
            </span>
            <StatusPill status={openBatch.status} />
          </div>
          <div className="text-[0.8125rem] text-muted">
            {openBatch.transferCount} transfers · created {openBatch.createdAt}
          </div>
        </div>
        <div className="px-5 py-2">
          {openBatch.sample.map((s) => (
            <div
              key={s.txHash}
              className="flex items-center gap-2.5 border-b border-hair py-[11px] last:border-b-0"
            >
              <StatusPill status="confirmed" />
              <span className="font-mono text-[0.8125rem] tabular-nums text-ink">
                {middleTruncate(s.txHash)} · {s.memo ?? "—"} · {formatAmount(s.amount, 7)}
              </span>
            </div>
          ))}
          <div className="py-[11px] text-[0.8125rem] text-muted">
            …and {openBatch.transferCount - openBatch.sample.length} more
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 items-center gap-6 rounded-[14px] border border-primary-line bg-primary-soft p-[22px] nav:grid-cols-2">
        <div>
          <div className="th-label mb-2.5 text-primary">Verify this yourself</div>
          <div className="mb-2 text-[1.0625rem] font-semibold text-ink">
            Don&apos;t trust the batch. Check it.
          </div>
          <div className="text-[0.8125rem] leading-relaxed text-muted">
            Export the proof and run the open SDK offline. It re-derives leaf → path → root without
            ever calling Inlet.
          </div>
        </div>
        <div className="rounded-xl bg-ink p-[18px] font-mono text-[0.8125rem] leading-[1.8] text-bg">
          <div className="opacity-55">import {"{ verifyTransferProof }"} from &quot;@inlet/sdk&quot;;</div>
          <div>&nbsp;</div>
          <div>const proof = await inlet.transfers.proof(id);</div>
          <div>const ok = await verifyTransferProof(</div>
          <div>&nbsp;&nbsp;transfer, proof.proofPath, proof.merkleRoot);</div>
          <div className="opacity-55">{"// true"}</div>
        </div>
      </div>
    </>
  );
}
