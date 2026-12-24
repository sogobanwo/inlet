"use client";

import { useState, useSyncExternalStore } from "react";
import { useRouter } from "next/navigation";
import { useTheme } from "next-themes";
import { InletWordmark } from "@inlet/brand";
import { Field, inputClass } from "@/components/ui/kit";
import { cn } from "@/lib/utils";

type Mode = "signin" | "signup" | "forgot";

const copy: Record<Mode, { heading: string; sub: string; cta: string; foot: [string, string] }> = {
  signin: {
    heading: "Welcome back",
    sub: "Sign in to your Inlet dashboard.",
    cta: "Sign in",
    foot: ["New to Inlet?", "Create an account"],
  },
  signup: {
    heading: "Create your account",
    sub: "Start detecting deposits in a free sandbox.",
    cta: "Create account",
    foot: ["Already have an account?", "Sign in"],
  },
  forgot: {
    heading: "Reset your password",
    sub: "We'll email you a reset link.",
    cta: "Send reset link",
    foot: ["Remembered it?", "Back to sign in"],
  },
};

const noopSubscribe = () => () => {};

export function AuthCard() {
  const router = useRouter();
  const { theme, setTheme } = useTheme();
  const mounted = useSyncExternalStore(noopSubscribe, () => true, () => false);
  const [mode, setMode] = useState<Mode>("signin");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(false);

  const c = copy[mode];

  const switchMode = (m: Mode) => {
    setMode(m);
    setError(false);
  };

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (loading) return;
    setError(false);
    setLoading(true);
    // No backend yet: validate shape, then route through the product flow.
    setTimeout(() => {
      setLoading(false);
      if (!email.includes("@") || (mode !== "forgot" && password.length < 8)) {
        setError(true);
        return;
      }
      if (mode === "signup") router.push("/onboarding");
      else if (mode === "signin") router.push("/overview");
      else switchMode("signin");
    }, 900);
  };

  return (
    <div className="relative flex min-h-screen items-center justify-center overflow-hidden bg-bg p-6 text-ink">
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0"
        style={{
          background:
            "radial-gradient(50% 40% at 20% 10%, var(--glow-cobalt) 0%, transparent 60%), radial-gradient(45% 40% at 82% 90%, var(--glow-camel) 0%, transparent 55%)",
        }}
      />

      <div className="absolute right-[22px] top-[22px] flex gap-2">
        <div className="flex gap-0.5 rounded-[9px] border border-hair bg-surface p-[3px]">
          {(["signin", "signup"] as const).map((m) => (
            <button
              key={m}
              type="button"
              onClick={() => switchMode(m)}
              className={cn(
                "cursor-pointer rounded-[7px] border-none px-3 py-1.5 text-[0.8125rem] font-medium",
                mode === m ? "bg-bg text-ink" : "bg-transparent text-muted",
              )}
            >
              {m === "signin" ? "Sign in" : "Sign up"}
            </button>
          ))}
        </div>
        <button
          type="button"
          aria-label="Toggle theme"
          onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
          className="h-[38px] w-[38px] cursor-pointer rounded-[9px] border border-hair bg-surface text-muted"
        >
          {mounted && theme === "dark" ? "☀" : "☾"}
        </button>
      </div>

      <div className="relative w-[400px] max-w-full">
        <div className="mb-7 text-center">
          <InletWordmark size={38} />
        </div>

        <div className="rounded-2xl border border-hair bg-surface p-[30px] shadow-[0_30px_70px_-40px_rgba(20,22,28,0.4)]">
          <h1 className="mb-1.5 text-center font-display text-[1.875rem] tracking-[-0.015em]">
            {c.heading}
          </h1>
          <p className="mb-6 text-center text-sm text-muted">{c.sub}</p>

          {error && (
            <div className="mb-4 flex items-center gap-2 rounded-[9px] border border-err bg-err-soft px-3 py-2.5 text-[0.8125rem] text-err">
              <span>✕</span>That email or password doesn&apos;t look right.
            </div>
          )}

          <form onSubmit={submit} className="flex flex-col gap-3.5">
            {mode === "signup" && (
              <Field label="Full name">
                <input placeholder="Ava Chen" className={inputClass} />
              </Field>
            )}
            <Field label="Work email">
              <input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="you@company.com"
                className={inputClass}
              />
            </Field>
            {mode !== "forgot" && (
              <label className="flex flex-col gap-1.5">
                <span className="field-label flex justify-between">
                  Password
                  <button
                    type="button"
                    onClick={() => switchMode("forgot")}
                    className="cursor-pointer border-none bg-transparent p-0 text-xs normal-case tracking-normal text-primary"
                  >
                    Forgot?
                  </button>
                </span>
                <input
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••••••••"
                  className={inputClass}
                />
              </label>
            )}

            <button
              type="submit"
              className="mt-2 flex w-full cursor-pointer items-center justify-center gap-2 rounded-[10px] border-none bg-primary p-3 text-[0.9375rem] font-semibold text-primary-ink transition-[filter] hover:brightness-[1.06]"
            >
              {loading && (
                <span
                  className="h-3.5 w-3.5 rounded-full border-2 border-[rgba(244,239,230,0.4)] border-t-[#f4efe6]"
                  style={{ animation: "auth-spin 0.7s linear infinite" }}
                />
              )}
              {c.cta}
            </button>
          </form>

          {mode !== "forgot" && (
            <>
              <div className="my-5 flex items-center gap-3">
                <div className="h-px flex-1 bg-hair" />
                <span className="text-xs text-muted">or</span>
                <div className="h-px flex-1 bg-hair" />
              </div>
              <button
                type="button"
                className="w-full cursor-pointer rounded-[10px] border border-line bg-bg p-[11px] text-sm font-medium text-ink transition-colors hover:border-primary"
              >
                Continue with SSO
              </button>
            </>
          )}
        </div>

        <p className="mt-5 text-center text-[0.8125rem] text-muted">
          {c.foot[0]}{" "}
          <button
            type="button"
            onClick={() =>
              switchMode(mode === "signin" ? "signup" : "signin")
            }
            className="cursor-pointer border-none bg-transparent p-0 text-[0.8125rem] font-medium text-primary"
          >
            {c.foot[1]}
          </button>
        </p>
      </div>
    </div>
  );
}
