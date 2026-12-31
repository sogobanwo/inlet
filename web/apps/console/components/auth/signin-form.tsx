"use client";

import { useState } from "react";
import { InletWordmark } from "@inlet/brand";
import { Btn, Field, inputClass } from "@/components/ui/kit";

export function SigninForm() {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState<{ email: string; token: string } | null>(null);

  async function signIn(form: FormData) {
    setBusy(true);
    setError("");
    const res = await fetch("/staff/api/session", {
      method: "POST",
      body: JSON.stringify({ ...Object.fromEntries(form), token: sent?.token }),
    }).catch(() => null);
    if (res?.ok && sent) return window.location.assign("/staff/overview");
    const body = (await res?.json().catch(() => null)) as { error?: string; codeToken?: string } | null;
    if (body?.codeToken) setSent({ email: String(form.get("email")), token: body.codeToken });
    else setError(body?.error ?? "Can't reach Inlet. Check your connection and try again.");
    setBusy(false);
  }

  return (
    <main className="flex min-h-screen items-center justify-center bg-bg p-5 text-ink">
      <div className="w-[400px] max-w-full">
        <div className="mb-7 text-center">
          <InletWordmark size={38} />
        </div>
        <div className="rounded-2xl border border-hair bg-surface p-6 sm:p-[30px]">
          <h1 className="mb-1.5 text-center font-display text-[1.875rem]">Staff sign in</h1>
          <p className="mb-6 text-center text-sm text-muted">{sent ? `Enter the code we sent to ${sent.email}.` : "For people who run Inlet."}</p>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              signIn(new FormData(e.currentTarget));
            }}
            className="flex flex-col gap-3.5"
          >
            {sent ? (
              <Field label="Code">
                <input key="code" name="code" required autoFocus inputMode="numeric" autoComplete="one-time-code" className={inputClass} />
              </Field>
            ) : (
              <>
                <Field label="Email">
                  <input name="email" type="email" required autoComplete="username" className={inputClass} />
                </Field>
                <Field label="Password">
                  <input name="password" type="password" required autoComplete="current-password" className={inputClass} />
                </Field>
              </>
            )}
            {error && <p role="alert" className="text-[0.8125rem] text-err">{error}</p>}
            <Btn type="submit" disabled={busy} className="mt-2 py-3 text-[0.9375rem] disabled:opacity-60">
              {busy ? "Checking…" : sent ? "Sign in" : "Continue"}
            </Btn>
            {sent && (
              <button
                type="button"
                className="cursor-pointer text-[0.8125rem] text-primary hover:underline"
                onClick={() => {
                  setSent(null);
                  setError("");
                }}
              >
                Start again
              </button>
            )}
          </form>
        </div>
        <p className="mt-5 text-center text-sm text-muted">
          Inlet customer?{" "}
          {/* Another app serves the dashboard, so this is a plain link. */}
          <a href="/signin" className="text-primary hover:underline">Sign in to the dashboard</a>
        </p>
      </div>
    </main>
  );
}
