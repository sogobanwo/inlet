"use client";

import Link from "next/link";
import { AuthShell, SubmitButton, TextField, newPassword } from "./auth-shell";
import { fields, useSubmit } from "./use-submit";

export function SignUpCard() {
  const { busy, error, submit } = useSubmit();
  return (
    <AuthShell
      title="Create your account"
      sub="Free on the Stellar test network. You can invite your team next."
      error={error}
      footer={<>Already have an account? <Link href="/signin" className="font-medium text-primary hover:underline">Sign in</Link></>}
    >
      <form
        className="flex flex-col gap-3.5"
        onSubmit={(e) => {
          e.preventDefault();
          submit("/api/account/signup", fields(e.currentTarget));
        }}
      >
        <TextField label="Business name" name="business_name" autoComplete="organization" maxLength={100} />
        <TextField label="Your name" name="name" autoComplete="name" maxLength={100} />
        <TextField label="Work email" name="email" type="email" autoComplete="username" maxLength={255} />
        <TextField label="Password" name="password" {...newPassword} />
        <p className="text-xs leading-relaxed text-muted">
          By creating an account you agree to the <a href="/legal/terms" className="text-primary hover:underline">terms</a> and
          the <a href="/legal/privacy" className="text-primary hover:underline">privacy policy</a>.
        </p>
        <SubmitButton busy={busy}>{busy ? "Sending your code…" : "Create account"}</SubmitButton>
      </form>
    </AuthShell>
  );
}
