"use client";

import { useState } from "react";

/** Posts a form that signs someone in, then opens their dashboard. */
export function useSubmit() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (path: string, body: unknown) => {
    setBusy(true);
    setError(null);
    const res = await fetch(path, { method: "POST", body: JSON.stringify(body) }).catch(() => null);
    if (res?.ok) {
      // A full page load also drops anything cached for a previous account.
      window.location.assign("/dashboard");
      return;
    }
    const answer = (await res?.json().catch(() => null)) as { error?: string } | null;
    setError(answer?.error ?? "Couldn't connect. Check your connection and try again.");
    setBusy(false);
  };

  return { busy, error, submit, clearError: () => setError(null) };
}

/** A submitted form's fields, by name. */
export const fields = (form: HTMLFormElement) =>
  Object.fromEntries(new FormData(form)) as Record<string, string>;
