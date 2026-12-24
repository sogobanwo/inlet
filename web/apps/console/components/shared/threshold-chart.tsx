"use client";

import { Bar, BarChart, Cell, ReferenceLine, ResponsiveContainer } from "recharts";

interface ThresholdChartProps {
  series: number[];
  threshold: number;
  /** Color for bars that breach the threshold. */
  breachColor?: string;
  height?: number;
}

/** Bar chart with a dashed threshold line; bars over the line turn amber. */
export function ThresholdChart({
  series,
  threshold,
  breachColor = "var(--warn)",
  height = 160,
}: ThresholdChartProps) {
  const data = series.map((value, i) => ({ i, value }));

  return (
    <div className="relative">
      <ResponsiveContainer width="100%" height={height}>
        <BarChart data={data} margin={{ top: 4, right: 0, bottom: 0, left: 0 }} barCategoryGap={1}>
          <ReferenceLine
            y={threshold}
            stroke="var(--warn)"
            strokeDasharray="4 4"
            label={{
              value: "threshold",
              position: "right",
              fill: "var(--warn)",
              fontSize: 11,
              fontFamily: "var(--font-mono)",
            }}
          />
          <Bar dataKey="value" radius={[2, 2, 0, 0]} isAnimationActive={false}>
            {data.map((d) => (
              <Cell key={d.i} fill={d.value >= threshold ? breachColor : "var(--chart-dim)"} />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
      <div className="mt-2 flex justify-between font-mono text-[0.6875rem] text-muted">
        <span>60m ago</span>
        <span>now</span>
      </div>
    </div>
  );
}
