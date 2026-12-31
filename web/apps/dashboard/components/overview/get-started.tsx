"use client";

import Link from "next/link";
import { useEnv } from "@/components/providers/env-provider";
import { Card } from "@/components/ui/kit";
import { useApiKeys, useTransfers, useWallets, useWebhookEndpoints } from "@/lib/api";
import { cn } from "@/lib/utils";

/** What a new business does first. Goes away once all of it is done. */
export function GetStarted() {
  const { me, readOnly } = useEnv();
  const shown = Boolean(me) && !readOnly;
  const keys = useApiKeys(shown);
  const wallets = useWallets();
  const endpoints = useWebhookEndpoints();
  const deposits = useTransfers({ limit: 8 });
  if (!shown || !keys.data || !wallets.data || !endpoints.data || !deposits.data) return null;

  const steps = [
    { done: keys.data.some((k) => k.active), href: "/dashboard/keys", label: "Create an API key", note: "Your server uses it to connect." },
    { done: wallets.data.length > 0, href: "/dashboard/wallets", label: "Create a wallet", note: "One for each customer or product." },
    {
      done: wallets.data.some((w) => w.deposit_routes.length > 0),
      href: "/dashboard/routes",
      label: "Create a deposit route",
      note: "An address and memo to share with a payer.",
    },
    { done: endpoints.data.length > 0, href: "/dashboard/webhooks", label: "Add a webhook", note: "Inlet tells your server when a deposit lands." },
    { done: deposits.data.length > 0, href: "/docs/getting-started/quickstart", label: "Receive a test deposit", note: "The quickstart shows you how." },
  ];
  const left = steps.filter((s) => !s.done).length;
  if (left === 0) return null;

  return (
    <Card className="p-[22px]">
      <h2 className="text-[1.0625rem] font-semibold tracking-[-0.01em] text-ink">Set up {me?.business_name}</h2>
      <p className="mt-[3px] mb-4 text-[0.8125rem] text-muted">{left} of {steps.length} steps left.</p>
      <ol className="grid gap-x-6 gap-y-3.5 sm:grid-cols-2 nav:grid-cols-3">
        {steps.map((s) => (
          <li key={s.href} className="flex gap-3">
            <span
              aria-hidden
              className={cn(
                "mt-px flex h-5 w-5 flex-none items-center justify-center rounded-full border text-[0.6875rem]",
                s.done ? "border-ok text-ok" : "border-line",
              )}
            >
              {s.done && "✓"}
            </span>
            <span className="text-sm">
              {s.done ? (
                <span className="text-muted">{s.label}<span className="sr-only"> (done)</span></span>
              ) : s.href.startsWith("/docs") ? (
                <a href={s.href} className="font-medium text-primary hover:underline">{s.label}</a>
              ) : (
                <Link href={s.href} className="font-medium text-primary hover:underline">{s.label}</Link>
              )}
              <span className="block text-[0.8125rem] text-muted">{s.note}</span>
            </span>
          </li>
        ))}
      </ol>
    </Card>
  );
}
