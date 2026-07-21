"use client";

import { useState } from "react";
import { Btn, PageHeader } from "@/components/ui/kit";
import { auditEntries } from "@/lib/data";
import type { AuditEntry } from "@/lib/types";
import { cn } from "@/lib/utils";

const filterChips = ["Operator", "Action", "Tenant", "Time"];
const gridCols = "grid-cols-[1fr_1fr_1.1fr_1fr_1.1fr_80px]";

export function AuditContent() {
  const [selected, setSelected] = useState<AuditEntry>(auditEntries[0]);

  return (
    <>
      <PageHeader
        title="Audit log"
        sub="Append-only trail of every staff action. Read-only, this is the accountability surface for the console."
        action={<Btn variant="secondary">Export</Btn>}
      />

      <div className="flex flex-wrap items-center gap-2">
        {filterChips.map((c) => (
          <div
            key={c}
            className="flex cursor-pointer items-center gap-2 rounded-lg border border-line bg-surface px-3 py-[7px] text-[0.8125rem] text-muted"
          >
            {c}
            <span className="text-[0.625rem]">▾</span>
          </div>
        ))}
        <div className="ml-auto inline-flex items-center gap-[7px] text-xs text-muted">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <rect x="3" y="11" width="18" height="11" rx="2" />
            <path d="M7 11V7a5 5 0 0 1 10 0v4" />
          </svg>
          append-only · immutable
        </div>
      </div>

      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className={cn("grid gap-3 border-b border-hair px-4 py-[11px]", gridCols)}>
          <div className="th-label">When</div>
          <div className="th-label">Operator</div>
          <div className="th-label">Action</div>
          <div className="th-label">Tenant</div>
          <div className="th-label">Resource</div>
          <div />
        </div>
        {auditEntries.map((e) => (
          <button
            key={e.id}
            type="button"
            onClick={() => setSelected(e)}
            className={cn(
              "grid w-full items-center gap-3 border-b border-hair px-4 py-[13px] text-left transition-colors last:border-b-0 hover:bg-[var(--hover)]",
              gridCols,
            )}
          >
            <span className="font-mono text-[0.8125rem] text-muted">{e.when.slice(11)}</span>
            <span className="text-[0.8125rem] text-ink">{e.operator}</span>
            <span className="font-mono text-[0.8125rem] tabular-nums text-primary">{e.action}</span>
            <span className="text-[0.8125rem] text-muted">{e.tenant}</span>
            <span className="font-mono text-[0.8125rem] tabular-nums text-muted">{e.resource}</span>
            <span className={cn("text-right text-[0.8125rem]", e.id === selected.id ? "text-primary" : "text-muted")}>
              {e.id === selected.id ? "Expanded" : "Expand ›"}
            </span>
          </button>
        ))}
      </div>

      <div className="overflow-hidden rounded-[14px] border border-hair bg-surface">
        <div className="flex items-center gap-2.5 border-b border-hair px-[18px] py-3.5">
          <span className="text-sm font-semibold text-ink">Entry detail</span>
          <span className="font-mono text-[0.8125rem] tabular-nums text-primary">{selected.action}</span>
          <span className="text-xs text-muted">
            {selected.when.slice(11)} · {selected.operator}
          </span>
        </div>
        <div className="grid grid-cols-1 gap-6 p-5 nav:grid-cols-2">
          <div>
            <div className="th-label mb-2">Before</div>
            <pre className="whitespace-pre-wrap rounded-[9px] border border-hair bg-bg p-3 font-mono text-[0.8125rem] leading-[1.7] text-ink">
              {selected.before}
            </pre>
          </div>
          <div>
            <div className="th-label mb-2">After</div>
            <pre className="whitespace-pre-wrap rounded-[9px] border border-hair bg-bg p-3 font-mono text-[0.8125rem] leading-[1.7] text-ink">
              {selected.after}
            </pre>
          </div>
        </div>
        <div className="px-5 pb-5">
          <div className="th-label mb-1.5">Note</div>
          <div className="text-sm leading-normal text-ink">{selected.note}</div>
        </div>
      </div>
    </>
  );
}
