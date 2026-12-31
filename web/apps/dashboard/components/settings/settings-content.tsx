"use client";

import { useTheme } from "next-themes";
import { useEnv } from "@/components/providers/env-provider";
import { PasswordCard } from "@/components/settings/password-card";
import { SignOutButton } from "@/components/shell/sign-out-button";
import { Btn, Card, KvRow, PageHeader } from "@/components/ui/kit";
import { roleNames } from "@/lib/roles";
import { stellar } from "@/lib/stellar";

export function SettingsContent() {
  const { env, demo, me } = useEnv();
  const { resolvedTheme, setTheme } = useTheme();

  return (
    <>
      <PageHeader title="Settings" />
      <Card className="max-w-[520px] p-[22px]">
        <h2 className="mb-2 text-[0.9375rem] font-semibold text-ink">Session</h2>
        {me ? (
          <>
            <KvRow k="business">{me.business_name}</KvRow>
            <KvRow k="signed in as">{me.email}</KvRow>
            <KvRow k="role">{roleNames[me.role]}</KvRow>
          </>
        ) : (
          <KvRow k="signed in with">{demo ? "Shared demo (read-only)" : "Your API key"}</KvRow>
        )}
        <KvRow k="environment">{env === "sandbox" ? "Sandbox" : "Live"}</KvRow>
        <KvRow k="proofs checked on">{stellar.networkName}</KvRow>
        <p className="my-4 text-[0.8125rem] leading-relaxed text-muted">
          {me
            ? "Everything here runs on the Stellar test network, with test money."
            : demo
              ? "Create an account to get your own dashboard, API keys and team."
              : "Your key decides the environment. To manage keys and your team, sign in with your email instead."}
        </p>
        <SignOutButton className="cursor-pointer rounded-[9px] border border-line bg-surface px-4 py-[9px] text-sm font-medium text-ink hover:border-primary">
          Sign out
        </SignOutButton>
      </Card>
      {me && <PasswordCard />}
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
