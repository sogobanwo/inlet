import { cn } from "@/lib/utils";

export function PageHeader({
  title,
  sub,
  action,
}: {
  title: string;
  sub?: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div>
        <div className="text-[1.0625rem] font-semibold tracking-[-0.01em] text-ink">{title}</div>
        {sub && <div className="mt-[3px] text-[0.8125rem] text-muted">{sub}</div>}
      </div>
      {action}
    </div>
  );
}

type BtnVariant = "primary" | "secondary" | "danger";

const btnClass: Record<BtnVariant, string> = {
  primary:
    "bg-primary text-primary-ink border border-transparent hover:brightness-[1.06] font-medium",
  secondary: "bg-surface text-ink border border-line hover:border-primary font-medium",
  danger: "bg-err-soft text-err border border-err font-medium hover:brightness-[1.04]",
};

export function Btn({
  variant = "primary",
  className,
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & { variant?: BtnVariant }) {
  return (
    <button
      type="button"
      className={cn(
        "cursor-pointer whitespace-nowrap rounded-[9px] px-4 py-[9px] text-sm transition-[filter,border-color]",
        btnClass[variant],
        className,
      )}
      {...props}
    />
  );
}

export function Card({ className, children }: { className?: string; children: React.ReactNode }) {
  return (
    <div className={cn("rounded-[14px] border border-hair bg-surface", className)}>{children}</div>
  );
}

export function Field({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="field-label">{label}</span>
      {children}
    </label>
  );
}

export const inputClass =
  "rounded-[10px] border border-line bg-bg px-[13px] py-[11px] text-[0.9375rem] text-ink outline-none transition-colors placeholder:text-muted/70 focus:border-primary";

export function KvRow({
  k,
  children,
}: {
  k: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex items-center justify-between gap-4 border-b border-hair py-[9px] last:border-b-0">
      <span className="font-mono text-[0.8125rem] text-muted">{k}</span>
      <span className="flex items-center gap-2 text-right">{children}</span>
    </div>
  );
}

export function SkeletonRows({ rows = 4 }: { rows?: number }) {
  const widths = [80, 150, 90, 120, 70, 50];
  return (
    <div className="overflow-hidden rounded-xl border border-hair bg-surface">
      {Array.from({ length: rows }).map((_, r) => (
        <div key={r} className="flex gap-4 border-b border-hair px-4 py-[15px] last:border-b-0">
          {widths.map((w, i) => (
            <div key={i} className="shimmer h-3 rounded-md" style={{ width: w }} />
          ))}
        </div>
      ))}
    </div>
  );
}

export function StateCard({
  title,
  body,
  action,
}: {
  title: string;
  body: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="flex-1 rounded-xl border border-dashed border-line bg-surface p-[22px] text-center">
      <div className="mb-1.5 text-[0.9375rem] font-semibold text-ink">{title}</div>
      <div className="mb-3.5 text-[0.8125rem] leading-normal text-muted">{body}</div>
      {action}
    </div>
  );
}
