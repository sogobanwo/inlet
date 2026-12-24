import type { Metadata } from "next";
import Link from "next/link";
import { StatusPill } from "@/components/ui/status-pill";
import { Sparkline } from "@/components/shared/sparkline";
import {
  healthCards,
  liveQueue,
  overviewStats,
  sparkSeries,
} from "@/lib/data";
import { cn } from "@/lib/utils";

export const metadata: Metadata = { title: "Overview" };

export default function OverviewPage() {
  return (
    <>
      <div className="flex flex-wrap items-center gap-3.5 rounded-xl border border-warn bg-warn-soft px-[18px] py-3.5">
        <span className="inline-flex items-center gap-2 text-[0.8125rem] font-medium text-warn">
          <span className="h-2 w-2 rounded-full bg-warn" />
          Anomaly
        </span>
        <span className="min-w-[220px] flex-1 text-sm text-ink">
          Ingestion lag on <b>stellar</b> exceeded 30s threshold{" "}
          <span className="text-muted">3m ago</span>. Auto-recovering.
        </span>
        <Link
          href="/chain-health"
          className="text-[0.8125rem] font-medium text-primary hover:underline"
        >
          Inspect chain health →
        </Link>
      </div>

      <div className="grid grid-cols-2 gap-3.5 sm:grid-cols-3 nav:grid-cols-5">
        {overviewStats.map((s) => (
          <div key={s.label} className="rounded-xl border border-hair bg-surface px-[18px] py-4">
            <div className="field-label mb-2.5 normal-case tracking-[0.04em]">{s.label}</div>
            <div className={cn("font-mono text-2xl font-medium leading-none tabular-nums", s.tone)}>
              {s.value}
            </div>
            <div className="mt-2 text-xs text-muted">{s.sub}</div>
          </div>
        ))}
      </div>

      <div className="grid grid-cols-1 gap-3.5 nav:grid-cols-3">
        {healthCards.map((h) => (
          <div key={h.title} className="rounded-[14px] border border-hair bg-surface p-[18px]">
            <div className="mb-1 flex items-center justify-between">
              <span className="text-sm font-semibold text-ink">{h.title}</span>
              <StatusPill status={h.status} />
            </div>
            <div className="mb-3.5 font-mono text-xl font-medium tabular-nums text-ink">{h.value}</div>
            <Sparkline series={sparkSeries(h.seed)} highlight={h.highlight} />
            <div className="mt-2 font-mono text-[0.6875rem] text-muted">last 60 min</div>
          </div>
        ))}
      </div>

      <div className="overflow-hidden rounded-[14px] border border-hair bg-surface">
        <div className="flex items-center justify-between border-b border-hair px-[18px] py-3.5">
          <div className="text-[0.9375rem] font-semibold text-ink">Arriving in reconciliation queue</div>
          <span className="inline-flex items-center gap-1.5 text-xs text-muted">
            <span
              className="h-[7px] w-[7px] rounded-full bg-ok"
              style={{ animation: "inlet-glow 2s ease-in-out infinite" }}
            />
            live
          </span>
        </div>
        {liveQueue.map((q) => (
          <div
            key={q.id}
            className="flex items-center gap-3.5 border-b border-hair px-[18px] py-3 transition-colors hover:bg-[var(--hover)]"
            style={{ animation: "inlet-feed-in 0.25s ease both" }}
          >
            <StatusPill status={q.severity} className="w-[92px] flex-none" />
            <span className="min-w-0 flex-1 text-[0.8125rem] text-ink">{q.reason}</span>
            <span className="w-[130px] flex-none overflow-hidden text-ellipsis whitespace-nowrap font-mono text-[0.8125rem] text-muted">
              {q.tenant}
            </span>
            <span className="w-[116px] flex-none font-mono text-[0.8125rem] text-primary">{q.tx}</span>
            <span className="w-11 flex-none text-right text-xs text-muted">{q.age}</span>
          </div>
        ))}
        <Link
          href="/reconciliation"
          className="block px-[18px] py-3 text-[0.8125rem] font-medium text-primary transition-colors hover:bg-[var(--hover)]"
        >
          Open reconciliation queue →
        </Link>
      </div>
    </>
  );
}
