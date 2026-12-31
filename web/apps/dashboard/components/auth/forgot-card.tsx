"use client";

import { useState } from "react";
import Link from "next/link";
import { AuthShell, SubmitButton, TextField } from "./auth-shell";
import { fields, post } from "./use-submit";

export function ForgotCard() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [sentTo, setSentTo] = useState<string | null>(null);
  const footer = <Link href="/signin" className="font-medium text-primary hover:underline">Back to sign in</Link>;

  if (sentTo) {
    return (
      <AuthShell
        title="Check your email"
        sub={<>If <span className="font-medium text-ink">{sentTo}</span> has an account, a link to set a new password is on its way. It works for 1 hour. If it isn&apos;t there, look in your spam folder.</>}
        footer={footer}
      />
    );
  }
  return (
    <AuthShell title="Set a new password" sub="We'll email you a link." error={error} footer={footer}>
      <form
        className="flex flex-col gap-3.5"
        onSubmit={async (e) => {
          e.preventDefault();
          const { email } = fields(e.currentTarget);
          setBusy(true);
          setError(null);
          const { problem } = await post("/api/account/forgot", { email });
          setBusy(false);
          if (problem) setError(problem);
          else setSentTo(email);
        }}
      >
        <TextField label="Email" name="email" type="email" autoComplete="username" />
        <SubmitButton busy={busy}>{busy ? "Sending…" : "Email me a link"}</SubmitButton>
      </form>
    </AuthShell>
  );
}
