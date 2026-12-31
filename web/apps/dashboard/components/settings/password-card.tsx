"use client";

import { useState } from "react";
import { useToast } from "@/components/providers/toast-provider";
import { Btn, Card, Field, inputClass } from "@/components/ui/kit";
import { useChangePassword } from "@/lib/api";

export function PasswordCard() {
  const toast = useToast();
  const change = useChangePassword();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  return (
    <Card className="max-w-[520px] p-[22px]">
      <h2 className="mb-3.5 text-[0.9375rem] font-semibold text-ink">Password</h2>
      <form
        className="flex flex-col gap-3.5"
        onSubmit={(e) => {
          e.preventDefault();
          change.mutate({ current, new: next }, {
            onSuccess: () => {
              setCurrent("");
              setNext("");
              toast("Password changed");
            },
          });
        }}
      >
        <Field label="Current password">
          <input type="password" required autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} className={inputClass} />
        </Field>
        <Field label="New password">
          <input type="password" required minLength={10} maxLength={72} autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} className={inputClass} />
          <span className="text-xs text-muted">At least 10 characters. You&apos;ll be signed out on your other devices.</span>
        </Field>
        {change.error && <p role="alert" className="text-[0.8125rem] text-err">{change.error.message}</p>}
        <div>
          <Btn type="submit" disabled={change.isPending}>{change.isPending ? "Saving…" : "Change password"}</Btn>
        </div>
      </form>
    </Card>
  );
}
