"use client";

import { Drawer } from "@/components/ui/drawer";
import { KvRow } from "@/components/ui/kit";
import { CopyButton } from "@/components/ui/copy-button";
import { StatusPill } from "@/components/ui/status-pill";
import { formatAmount, middleTruncate } from "@/lib/format";
import type { CrossTransfer } from "@/lib/types";
import { cn } from "@/lib/utils";

export function TransferDrawer({
  transfer,
  onClose,
}: {
  transfer: CrossTransfer | null;
  onClose: () => void;
}) {
  if (!transfer) return null;

  const amount = formatAmount(transfer.amountRaw, transfer.assetDecimals);
  const lineage = [
    { label: "Detected on-chain", done: true },
    {
      label: transfer.memo ? `Attributed via memo ${transfer.memo}` : "Attribution deferred (unrouted)",
      done: transfer.status !== "orphaned",
    },
    ...(transfer.reconTouched
      ? [{ label: "Touched by a reconciliation decision", done: true }]
      : []),
    {
      label: transfer.status === "failed" ? "Failed" : "Confirmed & settled",
      done: transfer.status === "confirmed",
    },
  ];

  return (
    <Drawer
      open={!!transfer}
      onClose={onClose}
      header={
        <div className="flex items-center gap-3">
          <StatusPill status={transfer.status} />
          <span className="font-mono text-sm text-ink">{middleTruncate(transfer.txHash)}</span>
        </div>
      }
    >
      <div className="mb-5 rounded-xl border border-accent-line bg-accent-soft px-4 py-3 text-[0.8125rem] leading-relaxed text-accent-text">
        You are viewing <b className="text-ink">{transfer.tenant}</b>&apos;s data. This lookup is
        recorded in the audit log.
      </div>

      <div className="th-label mb-1.5">Amount</div>
      <div className="mb-5 flex items-baseline gap-2">
        <span className="font-mono text-[1.75rem] font-medium tabular-nums text-ink">{amount}</span>
        <span className="text-muted">{transfer.assetSymbol}</span>
      </div>

      <div className="th-label mb-1.5">Fields</div>
      <KvRow k="tenant">
        <span className="font-mono text-[0.8125rem] tabular-nums text-ink">{transfer.tenant}</span>
      </KvRow>
      <KvRow k="tx_hash">
        <span className="break-all text-right font-mono text-[0.8125rem] tabular-nums text-ink">
          {middleTruncate(transfer.txHash, 8, 4)}
        </span>
        <CopyButton value={transfer.txHash} />
      </KvRow>
      <KvRow k="from">
        <span className="break-all text-right font-mono text-[0.8125rem] tabular-nums text-ink">
          {middleTruncate(transfer.fromAddress, 8, 4)}
        </span>
        <CopyButton value={transfer.fromAddress} />
      </KvRow>
      <KvRow k="memo">
        {transfer.memo ? (
          <>
            <span className="font-mono text-[0.8125rem] text-primary">{transfer.memo}</span>
            <CopyButton value={transfer.memo} />
          </>
        ) : (
          <span className="text-neutral">—</span>
        )}
      </KvRow>
      <KvRow k="amount_raw">
        <span className="break-all text-right font-mono text-[0.8125rem] tabular-nums text-accent-text">
          {transfer.amountRaw} ({amount})
        </span>
      </KvRow>
      <KvRow k="status">
        <span
          className={cn(
            "font-mono text-[0.8125rem]",
            transfer.status === "confirmed"
              ? "text-ok"
              : transfer.status === "pending"
                ? "text-warn"
                : transfer.status === "failed"
                  ? "text-err"
                  : "text-neutral",
          )}
        >
          {transfer.status}
        </span>
      </KvRow>
      <KvRow k="block_height">
        <span className="font-mono text-[0.8125rem] tabular-nums text-ink">
          {transfer.blockHeight.toLocaleString()}
        </span>
      </KvRow>
      <KvRow k="detected_at">
        <span className="font-mono text-[0.8125rem] tabular-nums text-ink">{transfer.detectedAt}</span>
      </KvRow>

      <div className="th-label mb-3 mt-6">Lineage</div>
      {lineage.map((step, i) => (
        <div key={step.label} className="flex items-start gap-3">
          <div className="flex flex-none flex-col items-center">
            <span
              className={cn(
                "h-3.5 w-3.5 rounded-full border-2 border-surface",
                step.done ? "bg-ok shadow-[0_0_0_1px_var(--ok)]" : "bg-hair",
              )}
            />
            {i < lineage.length - 1 && <span className="min-h-[22px] w-[2px] flex-1 bg-hair" />}
          </div>
          <div className="pb-3.5 text-sm font-medium text-ink">{step.label}</div>
        </div>
      ))}
    </Drawer>
  );
}
