"use client";

import { useState } from "react";
import Link from "next/link";
import { useEnv } from "@/components/providers/env-provider";
import { StatusPill } from "@/components/ui/status-pill";
import { VolumeChart } from "./volume-chart";
import { getData } from "@/lib/data";
import { formatAmount, middleTruncate } from "@/lib/format";
import { cn } from "@/lib/utils";

const checklist = [
  { done: true, label: "Create a wallet" },
  { done: false, label: "Add a webhook endpoint" },
  { done: false, label: "Make first API call" },
];

const stats = [
  { label: "Confirmed today", value: "128", delta: "+18 vs yesterday", tone: "text-ok" },
  { label: "Volume today", value: "341.2k", delta: "XLM · base units", tone: "text-muted" },
  { label: "Pending", value: "6", delta: "awaiting confirmations", tone: "text-warn" },
  { label: "Webhook success", value: "99.8%", delta: "last 24h", tone: "text-ok" },
];

export function OverviewContent() {
  const { env } = useEnv();
  const [showChecklist, setShowChecklist] = useState(true);
  const { transfers } = getData(env);
  const remaining = checklist.filter((c) => !c.done).length;
  const feed = transfers.slice(0, 6);

  return (
    <>
      {showChecklist && (
        <div className="flex flex-wrap items-center gap-5 rounded-[14px] border border-primary-line bg-primary-soft px-5 py-[18px]">
          <div className="min-w-[220px] flex-1">
            <div className="mb-1 text-[0.9375rem] font-semibold text-ink">Finish setting up Inlet</div>
            <div className="text-[0.8125rem] text-muted">
              {remaining} {remaining === 1 ? "step" : "steps"} left before you are live.
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            {checklist.map((item) => (
              <div
                key={item.label}
                className={cn(
                  "flex items-center gap-2 rounded-full border border-hair bg-bg px-3 py-1.5 text-[0.8125rem]",
                  item.done ? "text-ok" : "text-muted",
                )}
              >
                <span>{item.done ? "✓" : "○"}</span>
                {item.label}
              </div>
            ))}
          </div>
          <button
            type="button"
            title="Dismiss"
            onClick={() => setShowChecklist(false)}
            className="cursor-pointer border-none bg-transparent text-[0.8125rem] text-muted"
          >
            ✕
          </button>
        </div>
      )}

      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 nav:grid-cols-4">
        {stats.map((s) => (
          <div key={s.label} className="rounded-xl border border-hair bg-surface px-[18px] py-4">
            <div className="mb-2.5 field-label normal-case tracking-[0.04em]">{s.label}</div>
            <div className="font-mono text-[1.625rem] font-medium leading-none tabular-nums text-ink">
              {s.value}
            </div>
            <div className={cn("mt-2 text-xs", s.tone)}>{s.delta}</div>
          </div>
        ))}
      </div>

      <div className="grid grid-cols-1 items-stretch gap-4 nav:grid-cols-[1.35fr_1fr]">
        <div className="flex flex-col overflow-hidden rounded-[14px] border border-hair bg-surface">
          <div className="flex items-center justify-between border-b border-hair px-[18px] py-3.5">
            <div className="text-[0.9375rem] font-semibold text-ink">Live activity</div>
            <span className="inline-flex items-center gap-1.5 text-xs text-muted">
              <span
                className="h-[7px] w-[7px] rounded-full bg-ok"
                style={{ animation: "inlet-glow 2s ease-in-out infinite" }}
              />
              watching
            </span>
          </div>
          <div>
            {feed.map((t) => (
              <div
                key={t.id}
                className="flex items-center gap-3 border-b border-hair px-[18px] py-3 transition-colors hover:bg-[var(--hover)]"
                style={{ animation: "inlet-feed-in 0.25s ease both" }}
              >
                <StatusPill status={t.status} className="w-[92px] flex-none" />
                <span className="w-[116px] flex-none font-mono text-[0.8125rem] text-ink">
                  {middleTruncate(t.txHash)}
                </span>
                <span className="min-w-0 flex-1 overflow-hidden text-ellipsis whitespace-nowrap font-mono text-[0.8125rem] text-primary">
                  {t.memo ?? "—"}
                </span>
                <span className="flex-none text-right font-mono text-[0.8125rem] tabular-nums text-ink">
                  {formatAmount(t.amountRaw, t.assetDecimals)}
                </span>
                <span className="w-11 flex-none text-right text-xs text-muted">{t.age}</span>
              </div>
            ))}
          </div>
          <Link
            href="/transfers"
            className="px-[18px] py-3 text-[0.8125rem] font-medium text-primary transition-colors hover:bg-[var(--hover)]"
          >
            View all transfers →
          </Link>
        </div>

        <VolumeChart />
      </div>
    </>
  );
}
