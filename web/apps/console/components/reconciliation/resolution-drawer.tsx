"use client";

import { useState } from "react";
import { Drawer } from "@/components/ui/drawer";
import { Btn, KvRow } from "@/components/ui/kit";
import { CopyButton } from "@/components/ui/copy-button";
import { StatusPill } from "@/components/ui/status-pill";
import { useToast } from "@/components/providers/toast-provider";
import { formatAmount, middleTruncate } from "@/lib/format";
import { currentOperator } from "@/lib/data";
import type { ReconItem } from "@/lib/types";
import { cn } from "@/lib/utils";

const decisions = [
  { id: "assign", label: "Assign to account", primary: true },
  { id: "ignore", label: "Mark as ignored / dust", primary: false },
  { id: "rerun", label: "Re-run detection", primary: false },
  { id: "escalate", label: "Escalate to platform", primary: false },
];

const actionForDecision: Record<string, string> = {
  assign: "recon.assign",
  ignore: "recon.ignore",
  rerun: "recon.rerun",
  escalate: "recon.escalate",
};

export function ResolutionDrawer({
  item,
  onClose,
}: {
  item: ReconItem | null;
  onClose: () => void;
}) {
  const toast = useToast();
  const [decision, setDecision] = useState("assign");
  const [note, setNote] = useState("");

  if (!item) return null;

  const amount = formatAmount(item.amountRaw, 7);
  const target = item.candidates[0]?.account ?? "acct_stella_09";
  const auditLine = `${currentOperator.handle} · ${actionForDecision[decision]} · ${item.tenantId} · txn ${middleTruncate(item.txHash)} → ${target}`;

  const confirm = () => {
    toast("Logged to audit trail");
    onClose();
  };

  return (
    <Drawer
      open={!!item}
      onClose={onClose}
      width={560}
      header={
        <div className="flex items-center gap-3">
          <StatusPill status={item.severity} />
          <span className="font-mono text-sm text-ink">{middleTruncate(item.txHash)}</span>
        </div>
      }
    >
      <div className="mb-5 rounded-xl border border-err bg-err-soft px-4 py-3.5">
        <div className="th-label mb-1.5 text-err">Why it queued</div>
        <div className="text-sm leading-normal text-ink">
          The deposit carried memo{" "}
          <span className="font-mono text-primary">{item.memo}</span>, and {item.reason.toLowerCase()}{" "}
          on tenant <b>{item.tenant}</b>. It cannot be attributed automatically.
        </div>
      </div>

      <div className="th-label mb-1.5">Transfer</div>
      <KvRow k="tenant">
        <span className="break-all text-right font-mono text-[0.8125rem] tabular-nums text-ink">
          {item.tenant}
        </span>
        <CopyButton value={item.tenantId} />
      </KvRow>
      <KvRow k="chain">
        <span className="font-mono text-[0.8125rem] text-primary">stellar</span>
      </KvRow>
      <KvRow k="tx_hash">
        <span className="break-all text-right font-mono text-[0.8125rem] tabular-nums text-ink">
          {middleTruncate(item.txHash, 8, 4)}
        </span>
        <CopyButton value={item.txHash} />
      </KvRow>
      <KvRow k="from">
        <span className="break-all text-right font-mono text-[0.8125rem] tabular-nums text-ink">
          {middleTruncate(item.fromAddress, 8, 4)}
        </span>
        <CopyButton value={item.fromAddress} />
      </KvRow>
      <KvRow k="memo">
        <span className="font-mono text-[0.8125rem] text-primary">{item.memo}</span>
        {item.memo !== "—" && <CopyButton value={item.memo} />}
      </KvRow>
      <KvRow k="amount_raw">
        <span className="break-all text-right font-mono text-[0.8125rem] tabular-nums text-accent-text">
          {item.amountRaw} ({amount})
        </span>
      </KvRow>
      <KvRow k="block_height">
        <span className="font-mono text-[0.8125rem] tabular-nums text-ink">
          {item.blockHeight.toLocaleString()}
        </span>
      </KvRow>
      <KvRow k="detected_at">
        <span className="font-mono text-[0.8125rem] tabular-nums text-ink">{item.detectedAt}</span>
      </KvRow>

      {item.candidates.length > 0 && (
        <>
          <div className="th-label mb-2.5 mt-[22px]">Candidate matches</div>
          <div className="flex flex-col gap-2">
            {item.candidates.map((c) => (
              <div
                key={c.memo}
                className="flex items-center justify-between gap-3 rounded-[10px] border border-hair bg-surface px-3.5 py-[11px]"
              >
                <div>
                  <div className="font-mono text-[0.8125rem] text-primary">{c.memo}</div>
                  <div className="text-xs text-muted">
                    {c.account} · edit distance {c.editDistance}
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    setDecision("assign");
                    toast(`Selected ${c.account}`);
                  }}
                  className="cursor-pointer rounded-[7px] border border-primary-line px-2.5 py-[5px] text-xs text-primary"
                >
                  Assign
                </button>
              </div>
            ))}
          </div>
        </>
      )}

      <div className="th-label mb-2.5 mt-[22px]">Decision</div>
      <div className="grid grid-cols-2 gap-2">
        {decisions.map((d) => {
          const active = decision === d.id;
          return (
            <button
              key={d.id}
              type="button"
              onClick={() => setDecision(d.id)}
              className={cn(
                "cursor-pointer rounded-[10px] px-3.5 py-[11px] text-left text-sm font-medium transition-colors",
                active
                  ? "border-none bg-primary text-primary-ink"
                  : "border border-line bg-bg text-ink hover:border-primary",
              )}
            >
              {d.label}
            </button>
          );
        })}
      </div>

      <label className="mt-4 flex flex-col gap-1.5">
        <span className="field-label">Note (required)</span>
        <textarea
          rows={3}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          placeholder="Why this resolution? This is stored on the audit trail."
          className="resize-y rounded-[10px] border border-line bg-surface px-[13px] py-[11px] text-sm text-ink outline-none focus:border-primary"
        />
      </label>

      <div className="mt-3 rounded-[10px] border border-hair bg-surface px-3.5 py-3">
        <div className="th-label mb-1.5">Audit preview</div>
        <div className="break-all font-mono text-xs leading-relaxed text-ink">{auditLine}</div>
      </div>

      <div className="mt-4 flex justify-end gap-2.5">
        <Btn variant="secondary" onClick={onClose}>
          Cancel
        </Btn>
        <Btn onClick={confirm} disabled={!note.trim()}>
          Confirm & log
        </Btn>
      </div>
    </Drawer>
  );
}
