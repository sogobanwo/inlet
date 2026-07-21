"use client";

import { useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTheme } from "next-themes";
import { InletWordmark } from "@inlet/brand";
import { inputClass } from "@/components/ui/kit";

const noopSubscribe = () => () => {};

export function SigninScreen() {
  const router = useRouter();
  const { theme, setTheme } = useTheme();
  const mounted = useSyncExternalStore(noopSubscribe, () => true, () => false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(false);

  const sso = () => {
    setError(false);
    setLoading(true);
    setTimeout(() => {
      setLoading(false);
      router.push("/overview");
    }, 1000);
  };

  return (
    <div className="grid min-h-screen grid-cols-1 bg-bg text-ink nav:grid-cols-[1.1fr_0.9fr]">
      {/* Left context rail: dark, glows, unmistakably the staff console */}
      <div
        className="relative hidden min-h-screen flex-col justify-between overflow-hidden p-10 nav:flex"
        style={{ background: "#0f1116" }}
      >
        <div
          aria-hidden
          className="pointer-events-none absolute inset-0"
          style={{
            background:
              "radial-gradient(50% 40% at 20% 12%, rgba(63,111,209,0.28) 0%, transparent 60%), radial-gradient(45% 40% at 82% 88%, rgba(199,154,104,0.2) 0%, transparent 55%)",
          }}
        />
        <div className="relative inline-flex items-center gap-2.5">
          <InletWordmark size={30} color="#f4efe6" />
          <span className="rounded-[5px] border border-[rgba(199,154,104,0.34)] px-1.5 py-0.5 text-[0.6875rem] uppercase tracking-[0.1em] text-[#d9b48a]">
            Staff
          </span>
        </div>
        <div className="relative">
          <div className="mb-4 font-display text-[clamp(2rem,3.5vw,2.75rem)] leading-[1.08] tracking-[-0.015em] text-[#f4efe6]">
            Operations console
          </div>
          <p className="mb-6 max-w-[30em] text-[0.9375rem] leading-relaxed text-[rgba(244,239,230,0.6)]">
            Internal access only. This is the operator surface for the reconciliation queue, chain
            and delivery health, and the audit trail, separate from the customer dashboard.
          </p>
          <div className="flex items-center gap-2 font-mono text-xs text-[rgba(244,239,230,0.45)]">
            <span className="h-[7px] w-[7px] rounded-full bg-[#4bb596]" />
            admin_users · SAML · short-lived sessions
          </div>
        </div>
      </div>

      {/* Right: sign-in */}
      <div className="relative flex items-center justify-center p-8">
        <button
          type="button"
          aria-label="Toggle theme"
          onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
          className="absolute right-[22px] top-[22px] h-[38px] w-[38px] cursor-pointer rounded-[9px] border border-hair bg-surface text-muted"
        >
          {mounted && theme === "light" ? "☾" : "☀"}
        </button>

        <div className="w-[380px] max-w-full">
          <div className="mb-5 inline-flex items-center gap-2 rounded-full border border-accent-line bg-accent-soft px-[11px] py-[5px] text-[0.6875rem] uppercase tracking-[0.06em] text-accent-text">
            <span className="h-1.5 w-1.5 rounded-full bg-accent" />
            Staff access only
          </div>
          <h1 className="mb-1.5 font-display text-[2rem] tracking-[-0.015em]">Sign in to the console</h1>
          <p className="mb-[26px] text-sm text-muted">
            Use your Inlet identity provider. Customer accounts cannot sign in here.
          </p>

          {error && (
            <div className="mb-4 flex items-center gap-2 rounded-[9px] border border-err bg-err-soft px-3 py-2.5 text-[0.8125rem] text-err">
              <span>✕</span>This account is not provisioned for staff access.
            </div>
          )}

          <div className="flex flex-col gap-2.5">
            <button
              type="button"
              onClick={sso}
              className="flex w-full cursor-pointer items-center justify-center gap-2.5 rounded-[10px] border-none bg-primary p-3 text-[0.9375rem] font-semibold text-primary-ink"
            >
              {loading && (
                <span
                  className="h-3.5 w-3.5 rounded-full border-2 border-[rgba(244,239,230,0.4)] border-t-[#f4efe6]"
                  style={{ animation: "auth-spin 0.7s linear infinite" }}
                />
              )}
              Continue with Okta
            </button>
            <button
              type="button"
              onClick={sso}
              className="w-full cursor-pointer rounded-[10px] border border-line bg-surface p-3 text-[0.9375rem] font-medium text-ink"
            >
              Continue with Google Workspace
            </button>
          </div>

          <div className="my-[22px] flex items-center gap-3">
            <div className="h-px flex-1 bg-hair" />
            <span className="text-xs text-muted">emergency access</span>
            <div className="h-px flex-1 bg-hair" />
          </div>

          <div className="flex flex-col gap-3">
            <label className="flex flex-col gap-1.5">
              <span className="field-label">Staff email</span>
              <input type="email" placeholder="you@inlet.dev" className={inputClass} />
            </label>
            <label className="flex flex-col gap-1.5">
              <span className="field-label">Password</span>
              <input type="password" placeholder="••••••••••••" className={inputClass} />
            </label>
            <button
              type="button"
              onClick={() => setError(true)}
              className="w-full cursor-pointer rounded-[10px] border border-line bg-bg p-[11px] text-sm font-medium text-ink"
            >
              Sign in with password
            </button>
          </div>

          <p className="mt-[22px] text-xs leading-normal text-muted">
            Access is logged. Looking for your own wallets and transfers? Use the{" "}
            <Link href="https://dashboard.inlet.dev" className="text-primary">
              customer dashboard
            </Link>{" "}
            instead.
          </p>
        </div>
      </div>
    </div>
  );
}
