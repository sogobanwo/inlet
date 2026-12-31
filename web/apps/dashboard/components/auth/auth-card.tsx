"use client";

import { useState } from "react";
import Link from "next/link";
import { AuthShell, SubmitButton, TextField } from "./auth-shell";
import { fields, useSubmit } from "./use-submit";

const linkClass = "cursor-pointer font-medium text-primary hover:underline";

export function AuthCard({ demo }: { demo: boolean }) {
  const { busy, error, submit, clearError } = useSubmit();
  const [withKey, setWithKey] = useState(false);
  const [forgot, setForgot] = useState(false);

  return (
    <AuthShell
      title="Sign in"
      sub={withKey ? "Use one of your business's API keys." : "Open your business's dashboard."}
      error={error}
      footer={<>New to Inlet? <Link href="/signup" className={linkClass}>Create an account</Link></>}
    >
      <form
        className="flex flex-col gap-3.5"
        onSubmit={(e) => {
          e.preventDefault();
          submit(withKey ? "/api/session" : "/api/account/signin", fields(e.currentTarget));
        }}
      >
        {withKey ? (
          <TextField key="key" label="API key" name="apiKey" type="password" autoComplete="off" placeholder="inlet_sandbox_…" />
        ) : (
          <>
            <TextField key="email" label="Email" name="email" type="email" autoComplete="username" />
            <TextField key="password" label="Password" name="password" type="password" autoComplete="current-password" />
          </>
        )}
        <SubmitButton busy={busy}>{busy ? "Signing in…" : "Sign in"}</SubmitButton>
      </form>

      <div className="mt-4 flex justify-between gap-3 text-[0.8125rem]">
        <button
          type="button"
          className={linkClass}
          onClick={() => {
            clearError();
            setForgot(false);
            setWithKey(!withKey);
          }}
        >
          {withKey ? "Use email and password" : "Use an API key"}
        </button>
        {!withKey && (
          <button type="button" aria-expanded={forgot} className={linkClass} onClick={() => setForgot(!forgot)}>
            Forgot password?
          </button>
        )}
      </div>
      {forgot && (
        <p className="mt-3 text-[0.8125rem] leading-relaxed text-muted">
          Ask an owner of your business to send you a new link from their Team page. If you&apos;re the only
          owner, contact Inlet and we&apos;ll send you one.
        </p>
      )}

      {demo && (
        <>
          <div className="my-5 flex items-center gap-3">
            <div className="h-px flex-1 bg-hair" />
            <span className="text-xs text-muted">or</span>
            <div className="h-px flex-1 bg-hair" />
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={() => submit("/api/session", { demo: true })}
            className="w-full cursor-pointer rounded-[10px] border border-line bg-bg px-4 py-3 text-[0.9375rem] font-medium text-ink transition-colors hover:border-primary disabled:opacity-60"
          >
            Explore the demo
          </button>
        </>
      )}
    </AuthShell>
  );
}
