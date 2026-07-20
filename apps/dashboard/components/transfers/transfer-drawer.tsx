"use client";

import { Drawer } from "@/components/ui/drawer";
import { Btn, KvRow } from "@/components/ui/kit";
import { CopyButton } from "@/components/ui/copy-button";
import { StatusPill } from "@/components/ui/status-pill";
import { useToast } from "@/components/providers/toast-provider";
import { formatAmount, middleTruncate } from "@/lib/format";
import type { Transfer } from "@/lib/types";
import { cn } from "@/lib/utils";

export function TransferDrawer({
  transfer,
  onClose,
}: {
  transfer: Transfer | null;
  onClose: () => void;
}) {
  const toast = useToast();
  if (!transfer) return null;

  const amount = formatAmount(transfer.amountRaw, transfer.assetDecimals);
  const timeline = buildTimeline(transfer);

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
      <div className="th-label mb-1.5">Amount</div>
      <div className="mb-5 flex items-baseline gap-2">
        <span className="font-mono text-[1.75rem] font-medium tabular-nums text-ink">{amount}</span>
        <span className="text-muted">{transfer.assetSymbol}</span>
      </div>

      {transfer.status === "orphaned" && (
        <div className="mb-5 rounded-xl border border-neutral-soft bg-neutral-soft px-4 py-3 text-[0.8125rem] leading-relaxed text-muted">
          This deposit carried no memo that matched an active route, so Inlet could not attribute it.
          It is held unrouted rather than assigned to a guess. Create a route whose memo matches the
          incoming deposit, then it will attribute on the next detection.
        </div>
      )}

      <div className="th-label mb-1.5">Fields</div>
      <Field k="chain" value={transfer.chain} tone="primary" />
      <Field k="tx_hash" value={transfer.txHash} truncate copyable />
      <Field k="event_index" value={String(transfer.eventIndex)} />
      <Field k="outer_tx_hash" value={transfer.outerTxHash ?? "—"} truncate />
      <Field k="from" value={transfer.fromAddress} truncate copyable />
      <Field k="to" value={transfer.toAddress} truncate copyable />
      <Field k="memo_type" value={transfer.memoType ?? "—"} />
      <Field k="memo" value={transfer.memo ?? "—"} tone={transfer.memo ? "primary" : undefined} copyable={!!transfer.memo} />
      <KvRow k="amount_raw">
        <span className="break-all font-mono text-[0.8125rem] tabular-nums text-accent-text">
          {transfer.amountRaw} ({amount})
        </span>
      </KvRow>
      <Field k="status" value={transfer.status} tone={statusToneName(transfer.status)} />
      <Field k="block_height" value={transfer.blockHeight?.toLocaleString() ?? "—"} />
      <Field k="block_hash" value={transfer.blockHash ? middleTruncate(transfer.blockHash) : "—"} />
      <KvRow k="confirmations">
        <span
          className={cn(
            "font-mono text-[0.8125rem] tabular-nums",
            transfer.confirmations >= transfer.requiredConfirmations ? "text-ok" : "text-warn",
          )}
        >
          {transfer.confirmations} / {transfer.requiredConfirmations}
        </span>
      </KvRow>
      <Field k="detected_at" value={transfer.detectedAt} />
      <Field k="confirmed_at" value={transfer.confirmedAt ?? "—"} />

      <div className="th-label mb-3 mt-6">Status timeline</div>
      {timeline.map((step, i) => (
        <div key={step.label} className="flex items-start gap-3">
          <div className="flex flex-none flex-col items-center">
            <span
              className={cn(
                "h-3.5 w-3.5 rounded-full border-2 border-surface",
                step.done ? "bg-ok shadow-[0_0_0_1px_var(--ok)]" : "bg-hair",
              )}
            />
            {i < timeline.length - 1 && <span className="min-h-[22px] w-[2px] flex-1 bg-hair" />}
          </div>
          <div className="pb-3.5">
            <div className="text-sm font-medium text-ink">{step.label}</div>
            <div className="font-mono text-xs text-muted">{step.time}</div>
          </div>
        </div>
      ))}

      {transfer.proof && (
        <div className="mt-5 rounded-xl border border-primary-line bg-primary-soft p-4">
          <div className="mb-3 flex items-center justify-between gap-3">
            <div className="flex items-center gap-2 text-sm font-semibold text-ink">
              <span className="text-primary">◆</span>Settlement proof
            </div>
            <Btn onClick={() => toast("Proof exported")}>Export proof (JSON)</Btn>
          </div>
          <Field k="merkle_root" value={transfer.proof.merkleRoot} tone="primary" truncate copyable />
          <Field k="path_length" value={`${transfer.proof.pathLength} siblings`} />
          <div className="mt-3 rounded-lg bg-ink px-3 py-3 font-mono text-xs leading-relaxed text-bg opacity-[0.92]">
            verifyTransferProof(transfer, proof.proofPath, proof.merkleRoot) === true
          </div>
        </div>
      )}
    </Drawer>
  );
}

function Field({
  k,
  value,
  tone,
  truncate,
  copyable,
}: {
  k: string;
  value: string;
  tone?: "primary" | "ok" | "warn" | "err";
  truncate?: boolean;
  copyable?: boolean;
}) {
  const toneClass =
    tone === "primary"
      ? "text-primary"
      : tone === "ok"
        ? "text-ok"
        : tone === "warn"
          ? "text-warn"
          : tone === "err"
            ? "text-err"
            : "text-ink";
  return (
    <KvRow k={k}>
      <span className={cn("break-all font-mono text-[0.8125rem] tabular-nums", toneClass)}>
        {truncate && value.length > 20 ? middleTruncate(value, 8, 4) : value}
      </span>
      {copyable && <CopyButton value={value} />}
    </KvRow>
  );
}

function statusToneName(status: Transfer["status"]) {
  if (status === "confirmed") return "ok";
  if (status === "pending") return "warn";
  if (status === "failed") return "err";
  return undefined;
}

function buildTimeline(t: Transfer) {
  const time = (iso: string | null) => (iso ? iso.slice(11) : "pending");
  const steps = [
    { label: "Detected on-chain", time: time(t.detectedAt), done: true },
  ];
  if (t.memo) {
    steps.push({
      label: `Attributed via memo ${t.memo}`,
      time: t.status === "orphaned" ? "—" : time(t.detectedAt),
      done: t.status !== "orphaned",
    });
  } else {
    steps.push({ label: "Attribution deferred (unrouted)", time: "—", done: false });
  }
  steps.push({
    label: t.status === "failed" ? "Failed" : "Confirmed & settled",
    time: time(t.confirmedAt),
    done: t.status === "confirmed",
  });
  return steps;
}
