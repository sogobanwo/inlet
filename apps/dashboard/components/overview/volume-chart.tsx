"use client";

import { useMemo, useState } from "react";
import {
  Bar,
  BarChart,
  Cell,
  ResponsiveContainer,
  Tooltip,
  XAxis,
} from "recharts";
import { useEnv } from "@/components/providers/env-provider";
import { getChartSeries } from "@/lib/data";
import { formatCompact } from "@/lib/format";
import { cn } from "@/lib/utils";

type Range = "7d" | "30d" | "90d";

const rangeLabel: Record<Range, string> = {
  "7d": "last 7 days",
  "30d": "last 30 days",
  "90d": "last 90 days",
};

export function VolumeChart() {
  const { env } = useEnv();
  const [range, setRange] = useState<Range>("7d");

  const series = getChartSeries(env, range);
  const data = useMemo(
    () => series.map((value, i) => ({ i, value, today: i === series.length - 1 })),
    [series],
  );
  const total = series.reduce((a, b) => a + b, 0);

  return (
    <div className="flex flex-col rounded-[14px] border border-hair bg-surface p-[18px]">
      <div className="mb-1.5 flex items-center justify-between">
        <div className="text-[0.9375rem] font-semibold text-ink">Deposit volume</div>
        <div className="flex gap-0.5 rounded-lg border border-hair bg-bg p-0.5">
          {(["7d", "30d", "90d"] as const).map((r) => (
            <button
              key={r}
              type="button"
              onClick={() => setRange(r)}
              className={cn(
                "cursor-pointer rounded-md border-none px-[9px] py-1 font-mono text-xs",
                r === range
                  ? "bg-surface text-ink shadow-[0_1px_2px_rgba(0,0,0,0.08)]"
                  : "bg-transparent text-muted",
              )}
            >
              {r}
            </button>
          ))}
        </div>
      </div>
      <div className="font-mono text-[1.375rem] font-medium tabular-nums text-ink">
        {formatCompact(total)}
      </div>
      <div className="mb-4 text-xs text-muted">XLM · {rangeLabel[range]}</div>

      <div className="min-h-[150px] flex-1">
        <ResponsiveContainer width="100%" height={150}>
          <BarChart data={data} margin={{ top: 4, right: 0, bottom: 0, left: 0 }}>
            <XAxis dataKey="i" hide />
            <Tooltip
              cursor={{ fill: "var(--hover)" }}
              content={({ active, payload }) => {
                if (!active || !payload?.length) return null;
                const v = payload[0].value as number;
                return (
                  <div className="rounded-md border border-hair bg-surface px-2.5 py-1.5 font-mono text-xs text-ink shadow-sm">
                    {formatCompact(v)} XLM
                  </div>
                );
              }}
            />
            <Bar dataKey="value" radius={[4, 4, 0, 0]} isAnimationActive={false}>
              {data.map((d) => (
                <Cell key={d.i} fill={d.today ? "var(--accent)" : "var(--chart-dim)"} />
              ))}
            </Bar>
          </BarChart>
        </ResponsiveContainer>
      </div>
      <div className="mt-2 flex justify-between font-mono text-[0.6875rem] text-muted">
        <span>{range.replace("d", "d ago")}</span>
        <span className="text-accent">today</span>
      </div>
    </div>
  );
}
