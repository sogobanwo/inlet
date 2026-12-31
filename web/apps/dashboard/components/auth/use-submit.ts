"use client";

import { useState } from "react";

/** Posts JSON to this app. problem says what went wrong, in words for the person. */
export async function post(path: string, body: unknown): Promise<{ next?: string; problem?: string }> {
  const res = await fetch(path, { method: "POST", body: JSON.stringify(body) }).catch(() => null);
  const answer = (await res?.json().catch(() => null)) as { next?: string; error?: string } | null;
  if (res?.ok) return { next: answer?.next };
  return { problem: answer?.error ?? "Couldn't connect. Check your connection and try again." };
}

/** Posts a form that signs someone in, then opens what comes next. */
export function useSubmit() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (path: string, body: unknown) => {
    setBusy(true);
    setError(null);
    const { next, problem } = await post(path, body);
    if (!problem) {
      // A full page load also drops anything cached for a previous account.
      window.location.assign(next ?? "/dashboard");
      return;
    }
    setError(problem);
    setBusy(false);
  };

  return { busy, error, submit, setError };
}

/** A submitted form's fields, by name. */
export const fields = (form: HTMLFormElement) =>
  Object.fromEntries(new FormData(form)) as Record<string, string>;
