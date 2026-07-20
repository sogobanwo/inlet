import { cn } from "@/lib/utils";

export type StatusTone = "ok" | "warn" | "err" | "neutral";

const toneByStatus: Record<string, StatusTone> = {
  confirmed: "ok",
  active: "ok",
  delivered: "ok",
  anchored: "ok",
  pending: "warn",
  retrying: "warn",
  degraded: "warn",
  failed: "err",
  orphaned: "neutral",
  inactive: "neutral",
  disabled: "neutral",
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
