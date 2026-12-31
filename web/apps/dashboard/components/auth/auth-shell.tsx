"use client";

import { useSyncExternalStore } from "react";
import { useTheme } from "next-themes";
import { InletWordmark } from "@inlet/brand";
import { Field, inputClass } from "@/components/ui/kit";

const noopSubscribe = () => () => {};

/** The page around every form for people who aren't signed in yet. */
export function AuthShell({
  title,
  sub,
  error,
  footer,
  children,
}: {
  title: string;
  sub?: React.ReactNode;
  error?: string | null;
  footer?: React.ReactNode;
  children?: React.ReactNode;
}) {
  const { theme, setTheme } = useTheme();
  const mounted = useSyncExternalStore(noopSubscribe, () => true, () => false);

  return (
    <main className="relative flex min-h-screen items-center justify-center overflow-hidden bg-bg p-6 text-ink">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0"
        style={{
          background:
            "radial-gradient(50% 40% at 20% 10%, var(--glow-cobalt) 0%, transparent 60%), radial-gradient(45% 40% at 82% 90%, var(--glow-camel) 0%, transparent 55%)",
        }}
      />
      <button
        type="button"
        aria-label="Toggle theme"
        onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
        className="absolute right-5 top-5 h-[38px] w-[38px] cursor-pointer rounded-[9px] border border-hair bg-surface text-muted"
      >
        {mounted && theme === "dark" ? "☀" : "☾"}
      </button>

      <div className="relative w-[400px] max-w-full">
        <div className="mb-7 text-center">
          {/* The landing page is another app, so this is a full page load. */}
          <a href="/" aria-label="Inlet home" className="inline-flex">
            <InletWordmark size={38} />
          </a>
        </div>
        <div className="rounded-2xl border border-hair bg-surface p-[30px] shadow-[0_30px_70px_-40px_rgba(20,22,28,0.4)]">
          <h1 className="mb-1.5 text-center font-display text-[1.875rem] leading-tight tracking-[-0.015em] break-words">{title}</h1>
          {sub && <p className="mb-6 text-center text-sm text-muted break-words">{sub}</p>}
          {error && (
            <div role="alert" className="mb-4 rounded-[10px] border border-err bg-err-soft px-3.5 py-2.5 text-[0.8125rem] text-err">
              {error}
            </div>
          )}
          {children}
        </div>
        {footer && <div className="mt-5 text-center text-sm text-muted">{footer}</div>}
      </div>
    </main>
  );
}

export function TextField({ label, hint, ...props }: React.ComponentProps<"input"> & { label: string; hint?: string }) {
  return (
    <Field label={label}>
      <input required className={inputClass} {...props} />
      {hint && <span className="text-xs text-muted">{hint}</span>}
    </Field>
  );
}

export const newPassword = {
  type: "password",
  autoComplete: "new-password",
  minLength: 10,
  maxLength: 72,
  hint: "At least 10 characters",
} as const;

export function SubmitButton({ busy, children }: { busy: boolean; children: React.ReactNode }) {
  return (
    <button
      type="submit"
      disabled={busy}
      className="mt-1 cursor-pointer rounded-[10px] bg-primary px-4 py-3 text-[0.9375rem] font-semibold text-primary-ink transition-[filter] hover:brightness-[1.06] disabled:cursor-default disabled:opacity-60"
    >
      {children}
    </button>
  );
}
