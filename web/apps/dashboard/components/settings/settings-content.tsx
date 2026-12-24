"use client";

import { useTheme } from "next-themes";
import { useEnv } from "@/components/providers/env-provider";
import { SignOutButton } from "@/components/shell/sign-out-button";
import { Btn, Card, KvRow, PageHeader } from "@/components/ui/kit";
import { stellar } from "@/lib/stellar";

export function SettingsContent() {
  const { env, demo } = useEnv();
  const { resolvedTheme, setTheme } = useTheme();

  return (
    <>
      <PageHeader title="Settings" />
      <Card className="max-w-[520px] p-[22px]">
        <h2 className="mb-2 text-[0.9375rem] font-semibold text-ink">Session</h2>
        <KvRow k="signed in with">{demo ? "Shared demo (read-only)" : "Your API key"}</KvRow>
        <KvRow k="environment">{env === "sandbox" ? "Sandbox" : "Live"}</KvRow>
        <KvRow k="proofs checked on">{stellar.networkName}</KvRow>
        <p className="my-4 text-[0.8125rem] leading-relaxed text-muted">
          Your key decides the environment. To get a new key or replace a lost one, ask your Inlet
          contact.
        </p>
        <SignOutButton className="cursor-pointer rounded-[9px] border border-line bg-surface px-4 py-[9px] text-sm font-medium text-ink hover:border-primary">
          Sign out
        </SignOutButton>
      </Card>
      <Card className="max-w-[520px] p-[22px]">
        <h2 className="mb-3.5 text-[0.9375rem] font-semibold text-ink">Appearance</h2>
        <Btn
          variant="secondary"
          onClick={() => setTheme(resolvedTheme === "dark" ? "light" : "dark")}
        >
          Switch between light and dark
        </Btn>
      </Card>
    </>
  );
}
