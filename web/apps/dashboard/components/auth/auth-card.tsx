"use client";

import { useState, useSyncExternalStore } from "react";
import { useRouter } from "next/navigation";
import { useTheme } from "next-themes";
import { InletWordmark } from "@inlet/brand";
import { Field, inputClass } from "@/components/ui/kit";

const noopSubscribe = () => () => {};

export function AuthCard({ demo }: { demo: boolean }) {
  const router = useRouter();
  const { theme, setTheme } = useTheme();
  const mounted = useSyncExternalStore(noopSubscribe, () => true, () => false);
  const [apiKey, setApiKey] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const signIn = async (body: { apiKey: string } | { demo: true }) => {
    setLoading(true);
    setError(null);
    const res = await fetch("/api/session", { method: "POST", body: JSON.stringify(body) }).catch(
      () => null,
    );
    if (res?.ok) {
      router.push("/dashboard");
      return;
    }
    const answer = (await res?.json().catch(() => null)) as { error?: string } | null;
    setError(answer?.error ?? "Couldn't sign in. Check your connection and try again.");
    setLoading(false);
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

      <button
        type="button"
        aria-label="Toggle theme"
        onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
        className="absolute right-[22px] top-[22px] h-[38px] w-[38px] cursor-pointer rounded-[9px] border border-hair bg-surface text-muted"
      >
        {mounted && theme === "dark" ? "☀" : "☾"}
      </button>

      <div className="relative w-[400px] max-w-full">
        <div className="mb-7 text-center">
          <InletWordmark size={38} />
        </div>

        <div className="rounded-2xl border border-hair bg-surface p-[30px] shadow-[0_30px_70px_-40px_rgba(20,22,28,0.4)]">
          <h1 className="mb-1.5 text-center font-display text-[1.875rem] tracking-[-0.015em]">
            Sign in
          </h1>
          <p className="mb-6 text-center text-sm text-muted">Use your Inlet API key.</p>

          {error && (
            <div
              role="alert"
              className="mb-4 rounded-[9px] border border-err bg-err-soft px-3 py-2.5 text-[0.8125rem] text-err"
            >
              {error}
            </div>
          )}

          <form
            onSubmit={(e) => {
              e.preventDefault();
              signIn({ apiKey });
            }}
            className="flex flex-col gap-3.5"
          >
            <Field label="API key">
              <input
                type="password"
                required
                autoComplete="off"
                value={apiKey}
                onChange={(e) => setApiKey(e.target.value)}
                placeholder="inlet_sandbox_…"
                className={inputClass}
              />
            </Field>
            <button
              type="submit"
              disabled={loading}
              className="mt-2 w-full cursor-pointer rounded-[10px] border-none bg-primary p-3 text-[0.9375rem] font-semibold text-primary-ink transition-[filter] hover:brightness-[1.06] disabled:opacity-60"
            >
              {loading ? "Signing in…" : "Sign in"}
            </button>
          </form>

          {demo && (
            <>
              <div className="my-5 flex items-center gap-3">
                <div className="h-px flex-1 bg-hair" />
                <span className="text-xs text-muted">or</span>
                <div className="h-px flex-1 bg-hair" />
              </div>
              <button
                type="button"
                disabled={loading}
                onClick={() => signIn({ demo: true })}
                className="w-full cursor-pointer rounded-[10px] border border-line bg-bg p-[11px] text-sm font-medium text-ink transition-colors hover:border-primary disabled:opacity-60"
              >
                Explore the demo
              </button>
            </>
          )}
        </div>
      </div>
    </div>
  );
}
