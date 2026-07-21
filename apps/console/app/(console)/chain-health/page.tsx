import type { Metadata } from "next";
import { PageHeader } from "@/components/ui/kit";
import { StatusPill } from "@/components/ui/status-pill";
import { ThresholdChart } from "@/components/shared/threshold-chart";
import {
  chainStats,
  ingestionLagSeries,
  ingestionLagThreshold,
  recentBlocks,
} from "@/lib/data";
import { cn } from "@/lib/utils";

export const metadata: Metadata = { title: "Chain health" };

const gridCols = "grid-cols-[1fr_0.9fr_0.7fr_0.9fr_0.7fr]";

export default function ChainHealthPage() {
  return (
    <>
      <PageHeader
        title="Chain health"
        sub="Ingestion monitor. A block is processed in full or not at all. This is where that guarantee is watched."
      />

      <div className="flex flex-wrap items-center gap-3.5 rounded-xl border border-warn bg-warn-soft px-[18px] py-3.5">
        <span className="inline-flex items-center gap-2 text-[0.8125rem] font-medium text-warn">
          <span className="h-2 w-2 rounded-full bg-warn" />
          Warning
        </span>
        <span className="min-w-[220px] flex-1 text-sm text-ink">
          Block <span className="font-mono">4,192,079</span> is retrying ingestion (attempt 2). No
          partial state committed.
        </span>
      </div>

      <div className="grid grid-cols-2 gap-3.5 nav:grid-cols-4">
        {chainStats.map((s) => (
          <div key={s.label} className="rounded-xl border border-hair bg-surface px-[18px] py-4">
            <div className="field-label mb-2.5 normal-case tracking-[0.04em]">{s.label}</div>
            <div className={cn("font-mono text-2xl font-medium leading-none tabular-nums", s.tone)}>
              {s.value}
            </div>
            <div className="mt-2 text-xs text-muted">{s.sub}</div>
          </div>
        ))}
      </div>

      <div>
        <div className="mb-2.5 text-sm font-semibold text-ink">Ingestion lag · last 60 min</div>
        <div className="rounded-[14px] border border-hair bg-surface p-5">
          <ThresholdChart series={ingestionLagSeries} threshold={ingestionLagThreshold} />
        </div>
      </div>

      <div className="text-[1.0625rem] font-semibold text-ink">Recent blocks</div>
      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className={cn("grid gap-3 border-b border-hair px-4 py-[11px]", gridCols)}>
          <div className="th-label">Block</div>
          <div className="th-label">Status</div>
          <div className="th-label text-right">Transfers</div>
          <div className="th-label">Ingested</div>
          <div className="th-label text-right">Duration</div>
        </div>
        {recentBlocks.map((b) => (
          <div
            key={b.height}
            className={cn("grid items-center gap-3 border-b border-hair px-4 py-[13px] last:border-b-0", gridCols)}
          >
            <span className="font-mono text-[0.8125rem] tabular-nums text-ink">
              {b.height.toLocaleString()}
            </span>
            <StatusPill status={b.status} />
            <span className="text-right font-mono text-[0.8125rem] tabular-nums text-muted">
              {b.transfers ?? "—"}
            </span>
            <span className="text-[0.8125rem] text-muted">{b.ingestedAgo ?? "—"}</span>
            <span className="text-right font-mono text-[0.8125rem] tabular-nums text-muted">
              {b.durationMs ? `${b.durationMs}ms` : "—"}
            </span>
          </div>
        ))}
      </div>
    </>
  );
}
