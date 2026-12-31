"use client";

import { useEffect, useState } from "react";
import { roleAbilities, roleNames } from "@/lib/roles";
import type { Role } from "@/lib/types";
import { AuthShell, SubmitButton, TextField, newPassword } from "./auth-shell";
import { fields, useSubmit } from "./use-submit";

interface Details {
  business_name: string;
  email: string;
  role: Role;
  is_member: boolean;
}

/** Opened from an invite link. Its secret follows the #, which browsers never send to a server. */
export function JoinCard() {
  const { busy, error, submit } = useSubmit();
  const [link, setLink] = useState<{ token: string; details: Details } | null>(null);
  const [problem, setProblem] = useState<string | null>(null);

  useEffect(() => {
    const load = async () => {
      const token = window.location.hash.slice(1);
      const res = await fetch("/api/account/invite", { method: "POST", body: JSON.stringify({ token }) }).catch(() => null);
      const answer = await res?.json().catch(() => null);
      if (res?.ok) setLink({ token, details: answer });
      else setProblem(answer?.error ?? "Couldn't connect. Check your connection and refresh this page.");
    };
    load();
  }, []);

  if (problem) return <AuthShell title="This link doesn't work" sub={problem} />;
  if (!link) return <AuthShell title="Opening your link…" />;

  const { business_name, email, role, is_member } = link.details;
  return (
    <AuthShell
      title={is_member ? "Set a new password" : `Join ${business_name}`}
      sub={is_member ? `For ${email} at ${business_name}.` : `${roleNames[role]}: ${roleAbilities[role].replace("Can", "can")}.`}
      error={error}
    >
      <form
        className="flex flex-col gap-3.5"
        onSubmit={(e) => {
          e.preventDefault();
          submit("/api/account/join", { ...fields(e.currentTarget), token: link.token });
        }}
      >
        <TextField label="Email" name="email" type="email" autoComplete="username" value={email} readOnly />
        {!is_member && <TextField label="Your name" name="name" autoComplete="name" maxLength={100} />}
        <TextField label={is_member ? "New password" : "Choose a password"} name="password" {...newPassword} />
        <SubmitButton busy={busy}>{is_member ? "Save and sign in" : "Join"}</SubmitButton>
      </form>
    </AuthShell>
  );
}
