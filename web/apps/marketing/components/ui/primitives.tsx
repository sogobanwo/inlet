import Link from "next/link";
import { cn } from "@/lib/utils";

export function Container({
  className,
  children,
}: {
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div className={cn("mx-auto max-w-[1200px] px-6", className)}>{children}</div>
  );
}

export function Eyebrow({
  className,
  children,
}: {
  className?: string;
  children: React.ReactNode;
}) {
  return <div className={cn("eyebrow text-accent", className)}>{children}</div>;
}

interface SectionHeadingProps {
  eyebrow?: string;
  title: React.ReactNode;
  lede?: React.ReactNode;
  center?: boolean;
  className?: string;
}

export function SectionHeading({
  eyebrow,
  title,
  lede,
  center,
  className,
}: SectionHeadingProps) {
  return (
    <div className={cn(center && "text-center", className)}>
      {eyebrow ? <Eyebrow className="mb-3">{eyebrow}</Eyebrow> : null}
      <h2 className={cn("display-lg mb-3 text-ink", center && "mx-auto")}>{title}</h2>
      {lede ? (
        <p
          className={cn(
            "max-w-[40em] text-base leading-relaxed text-muted",
            center && "mx-auto",
          )}
        >
          {lede}
        </p>
      ) : null}
    </div>
  );
}

type ButtonVariant = "primary" | "secondary" | "bone" | "outline-bone";

const buttonStyles: Record<ButtonVariant, string> = {
  primary:
    "bg-primary text-primary-ink font-medium transition-[filter] hover:brightness-[1.08]",
  secondary:
    "bg-surface text-ink font-medium border border-line transition-colors hover:border-primary hover:text-primary",
  bone: "bg-[#f4efe6] text-[#14161c] font-semibold transition-[filter] hover:brightness-95",
  "outline-bone":
    "text-[#f4efe6] font-medium border border-[rgba(244,239,230,0.3)] transition-colors hover:bg-[rgba(244,239,230,0.08)]",
};

/** Paths the dashboard app serves on the same address. */
const OTHER_APP_PATHS = /^\/(signin|signup|join|dashboard|receipt|shop|docs)\b/;

/** Other sites and the dashboard need a full page load, so they get a plain link. */
export function SiteLink({ href, ...props }: React.ComponentProps<"a"> & { href: string }) {
  const internal = href.startsWith("/") && !OTHER_APP_PATHS.test(href);
  return internal ? <Link href={href} {...props} /> : <a href={href} {...props} />;
}

export function ButtonLink({
  href,
  variant = "primary",
  className,
  children,
}: {
  href: string;
  variant?: ButtonVariant;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <SiteLink
      href={href}
      className={cn(
        "inline-block rounded-[10px] px-[22px] py-[13px] text-[0.9375rem]",
        buttonStyles[variant],
        className,
      )}
    >
      {children}
    </SiteLink>
  );
}

export interface KvRow {
  k: string;
  v: string;
  tone?: "ink" | "primary" | "accent" | "ok";
}

const kvTone: Record<NonNullable<KvRow["tone"]>, string> = {
  ink: "text-ink",
  primary: "text-primary",
  accent: "text-accent",
  ok: "text-ok",
};

/** Mono key/value artifact card, used for pipeline stage evidence. */
export function KvCard({ title, rows }: { title: string; rows: KvRow[] }) {
  return (
    <div className="overflow-hidden rounded-[14px] border border-hair bg-surface">
      <div className="border-b border-hair px-4 py-3 font-mono text-xs text-muted">
        {title}
      </div>
      <div className="p-[18px] font-mono text-[0.8125rem] leading-[1.7] tabular-nums">
        {rows.map((row) => (
          <div key={row.k} className="flex justify-between gap-4 py-[3px]">
            <span className="text-muted">{row.k}</span>
            <span className={cn("text-right", kvTone[row.tone ?? "ink"])}>{row.v}</span>
          </div>
        ))}
      </div>
    </div>
  );
}
