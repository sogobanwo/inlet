"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { AuthShell, SubmitButton, TextField } from "./auth-shell";
import { fields, post, useSubmit } from "./use-submit";

const WAIT = 30; // seconds; the API won't send another sooner

export function CodeCard({ email, from }: { email: string; from: "signup" | "signin" }) {
  const { busy, error, submit, setError } = useSubmit();
  const [wait, setWait] = useState(WAIT);
  const [sentAgain, setSentAgain] = useState(false);

  useEffect(() => {
    if (wait === 0) return;
    const timer = setTimeout(() => setWait(wait - 1), 1000);
    return () => clearTimeout(timer);
  }, [wait]);

  const resend = async () => {
    setError(null);
    setSentAgain(false);
    setWait(WAIT);
    const { problem } = await post("/api/account/resend", {});
    if (problem) setError(problem);
    else setSentAgain(true);
  };

  return (
    <AuthShell
      title="Check your email"
      sub={<>We sent a 6-digit code to <span className="font-medium text-ink">{email}</span>.</>}
      error={error}
      footer={
        <Link href={`/${from}`} className="font-medium text-primary hover:underline">
          {from === "signup" ? "Use a different email" : "Back to sign in"}
        </Link>
      }
    >
      <form
        className="flex flex-col gap-3.5"
        onSubmit={(e) => {
          e.preventDefault();
          submit("/api/account/code", fields(e.currentTarget));
        }}
      >
        <TextField
          label="Code"
          name="code"
          inputMode="numeric"
          autoComplete="one-time-code"
          autoFocus
          pattern="\s*(\d\s*){6}"
          title="The 6 digits from the email"
          hint="It works for 10 minutes. If it isn't there, look in your spam folder."
        />
        <SubmitButton busy={busy}>{busy ? "Checking…" : "Continue"}</SubmitButton>
      </form>
      <p className="mt-4 text-center text-[0.8125rem] text-muted" aria-live="polite">
        {sentAgain && "We sent a new code. "}
        {wait > 0 ? (
          `You can ask for ${sentAgain ? "another" : "a new one"} in ${wait}s.`
        ) : (
          <button type="button" onClick={resend} className="cursor-pointer font-medium text-primary hover:underline">
            Send a new code
          </button>
        )}
      </p>
    </AuthShell>
  );
}
