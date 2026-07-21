import { cn } from "@/lib/utils";

export type StatusTone = "ok" | "warn" | "err" | "neutral";

// Two axes reuse one scale: queue severity and health thresholds.
const toneByStatus: Record<string, StatusTone> = {
  // customer-transfer vocabulary (cross-tenant transfers screen)
  confirmed: "ok",
  pending: "warn",
  failed: "err",
  orphaned: "neutral",
  // health thresholds
  ok: "ok",
  healthy: "ok",
  active: "ok",
  delivered: "ok",
  anchored: "ok",
  degraded: "warn",
  warning: "warn",
  retrying: "warn",
  down: "err",
  failing: "err",
  suspended: "err",
  inactive: "neutral",
  disabled: "neutral",
  // queue severity
  critical: "err",
  high: "err",
  medium: "warn",
  low: "neutral",
};

const toneClass: Record<StatusTone, string> = {
  ok: "text-ok",
  warn: "text-warn",
  err: "text-err",
  neutral: "text-neutral",
};

const dotClass: Record<StatusTone, string> = {
  ok: "bg-ok",
  warn: "bg-warn",
  err: "bg-err",
  neutral: "bg-neutral",
};

export function statusTone(status: string): StatusTone {
  return toneByStatus[status] ?? "neutral";
}

/** Dot + label, never color alone. */
export function StatusPill({ status, className }: { status: string; className?: string }) {
  const tone = statusTone(status);
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 text-xs capitalize",
        toneClass[tone],
        className,
      )}
    >
      <span className={cn("h-[7px] w-[7px] flex-none rounded-full", dotClass[tone])} />
      {status}
    </span>
  );
}
