import { cn } from "@/lib/utils";

/** Lightweight inline bars for the overview health small-multiples. */
export function Sparkline({
  series,
  highlight,
}: {
  series: number[];
  highlight: "accent" | "warn";
}) {
  const hi = highlight === "accent" ? "bg-accent" : "bg-warn";
  return (
    <div className="flex h-12 items-end gap-[3px]">
      {series.map((h, i) => (
        <div
          key={i}
          className={cn(
            "min-h-[2px] flex-1 rounded-t-[2px]",
            i >= series.length - 2 ? hi : "bg-[var(--chart-dim)]",
          )}
          style={{ height: `${h}%` }}
        />
      ))}
    </div>
  );
}
