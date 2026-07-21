"use client";

import { useMemo, useState } from "react";
import { Btn, PageHeader, SkeletonRows, StateCard } from "@/components/ui/kit";
import { StatusPill } from "@/components/ui/status-pill";
import { useToast } from "@/components/providers/toast-provider";
import { reconItems } from "@/lib/data";
import { formatAmount, middleTruncate } from "@/lib/format";
import type { ReconItem, Severity } from "@/lib/types";
import { ResolutionDrawer } from "./resolution-drawer";
import { cn } from "@/lib/utils";

const severityFilters: { label: string; value: Severity | "all" }[] = [
  { label: "All", value: "all" },
  { label: "Critical", value: "critical" },
  { label: "High", value: "high" },
  { label: "Medium", value: "medium" },
  { label: "Low", value: "low" },
];

const filterChips = ["Reason", "Tenant", "Assignee", "Age"];
const gridCols = "grid-cols-[0.9fr_1.5fr_1fr_1fr_0.9fr_0.6fr_0.9fr]";

export function ReconciliationContent() {
  const toast = useToast();
  const [severity, setSeverity] = useState<Severity | "all">("all");
  const [bulk, setBulk] = useState(false);
  const [selected, setSelected] = useState<ReconItem | null>(null);

  const rows = useMemo(
    () => (severity === "all" ? reconItems : reconItems.filter((r) => r.severity === severity)),
    [severity],
  );

  return (
    <>
      <PageHeader
        title="Reconciliation queue"
        sub="Transfers that did not cleanly resolve. Triage, decide, and every action is audited."
        action={
          <div className="flex gap-2.5">
            <Btn variant="secondary" onClick={() => setBulk((b) => !b)}>
              Bulk triage
            </Btn>
            <Btn variant="secondary" onClick={() => toast("Queue exported")}>
              Export queue
            </Btn>
          </div>
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        {severityFilters.map((f) => (
          <button
            key={f.value}
            type="button"
            onClick={() => setSeverity(f.value)}
            className={cn(
              "cursor-pointer rounded-lg border px-3 py-[7px] text-[0.8125rem]",
              severity === f.value
                ? "border-primary bg-primary-soft text-primary"
                : "border-line bg-surface text-muted hover:text-ink",
            )}
          >
            {f.label}
          </button>
        ))}
        <div className="mx-1 h-[22px] w-px bg-hair" />
        {filterChips.map((c) => (
          <div
            key={c}
            className="flex cursor-pointer items-center gap-2 rounded-lg border border-line bg-surface px-3 py-[7px] text-[0.8125rem] text-muted"
          >
            {c}
            <span className="text-[0.625rem]">▾</span>
          </div>
        ))}
      </div>

      {bulk && (
        <div className="flex flex-wrap items-center gap-3.5 rounded-xl border border-primary-line bg-primary-soft px-4 py-3">
          <span className="text-sm font-medium text-primary">3 selected</span>
          <span className="text-[0.8125rem] text-muted">
            Apply one decision to all selected items. You&apos;ll confirm and add a note before it&apos;s
            logged.
          </span>
          <div className="ml-auto flex gap-2">
            <Btn variant="secondary" onClick={() => toast("Bulk assign staged")}>
              Assign to route
            </Btn>
            <Btn variant="secondary" onClick={() => toast("Bulk mark staged")}>
              Mark as dust
            </Btn>
            <Btn variant="secondary" onClick={() => setBulk(false)}>
              Cancel
            </Btn>
          </div>
        </div>
      )}

      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className={cn("grid gap-3 border-b border-hair px-4 py-[11px]", gridCols)}>
          <div className="th-label">Severity</div>
          <div className="th-label">Reason</div>
          <div className="th-label">Tenant</div>
          <div className="th-label">Tx hash</div>
          <div className="th-label text-right">Amount</div>
          <div className="th-label text-right">Age</div>
          <div className="th-label">Assignee</div>
        </div>
        {rows.map((item) => (
          <button
            key={item.id}
            type="button"
            onClick={() => setSelected(item)}
            className={cn(
              "grid w-full items-center gap-3 border-b border-hair px-4 py-[13px] text-left transition-colors last:border-b-0 hover:bg-[var(--hover)]",
              gridCols,
            )}
          >
            <StatusPill status={item.severity} />
            <span className="text-[0.8125rem] text-ink">{item.reason}</span>
            <span className="text-[0.8125rem] text-muted">{item.tenant}</span>
            <span className="font-mono text-[0.8125rem] tabular-nums text-primary">
              {middleTruncate(item.txHash)}
            </span>
            <span className="text-right font-mono text-[0.8125rem] tabular-nums text-ink">
              {formatAmount(item.amountRaw, 7)}
            </span>
            <span className="text-right text-xs text-muted">{item.age}</span>
            <span className={cn("text-xs", item.assignee ? "text-muted" : "text-neutral")}>
              {item.assignee ?? "unassigned"}
            </span>
          </button>
        ))}
      </div>
      <div className="flex items-center justify-between gap-4 text-[0.8125rem] text-muted">
        <span>
          Showing <b className="text-ink">{rows.length}</b> of <b className="text-ink">7</b> open
        </span>
        <span>Sorted by severity, then age</span>
      </div>

      <div className="mt-2 flex items-center gap-3">
        <span className="th-label">Queue states</span>
        <div className="h-px flex-1 bg-hair" />
      </div>
      <div className="flex flex-wrap gap-3.5">
        <StateCard
          title="Queue clear"
          body="Nothing needs a human right now. New exceptions will appear here in real time."
        />
        <StateCard
          title="Couldn't load queue"
          body="Something went wrong on our side. The queue itself is unaffected."
          action={<Btn variant="secondary">Retry</Btn>}
        />
      </div>
      <div>
        <div className="mb-2 text-xs text-muted">Loading skeleton</div>
        <SkeletonRows rows={4} />
      </div>

      <ResolutionDrawer item={selected} onClose={() => setSelected(null)} />
    </>
  );
}
