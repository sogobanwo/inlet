"use client";

import Link from "next/link";
import { PageHeader } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { duration } from "@/components/ui/value";
import { useChains, useTokens, useTransfers, useUnmatched, useWebhookHealth } from "@/lib/api";
import { cn } from "@/lib/utils";
import { TransferTable } from "./transfers";

export function OverviewScreen() {
  const unmatched = useUnmatched().data;
  const tokens = useTokens().data?.filter((t) => !t.verified && t.transfer_count > 0);
  const failed = useWebhookHealth().data?.reduce((n, w) => n + w.failed, 0);
  const chain = useChains().data?.[0];
  const latest = useTransfers({ limit: 8 });

  const tiles: { label: string; href: string; value?: string | number; note: string; bad: boolean }[] = [
    { label: "Unmatched deposits", href: "/reconciliation", value: unmatched?.length, note: "need an owner", bad: Boolean(unmatched?.length) },
    { label: "Tokens to review", href: "/tokens", value: tokens?.length, note: "customers aren't told about these", bad: Boolean(tokens?.length) },
    { label: "Failed webhooks", href: "/health", value: failed, note: "never reached the customer", bad: Boolean(failed) },
    {
      label: "Stellar",
      href: "/health",
      value: chain && (chain.sync_status === "healthy" ? "Up to date" : chain.sync_status),
      note: chain ? `ledger read ${duration(chain.cursor_age_seconds)} ago` : "",
      bad: Boolean(chain && chain.sync_status !== "healthy"),
    },
  ];

  return (
    <>
      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
        {tiles.map((t) => (
          <Link key={t.label} href={t.href} className="rounded-xl border border-hair bg-surface px-[18px] py-4 transition-colors hover:border-primary">
            <div className="mb-2 text-[0.8125rem] text-muted">{t.label}</div>
            <div className={cn("text-[1.625rem] font-medium capitalize", t.bad ? "text-err" : "text-ink")}>{t.value ?? "…"}</div>
            <div className="mt-1 text-xs text-muted">{t.note}</div>
          </Link>
        ))}
      </div>
      <PageHeader
        title="Latest transfers"
        action={<Link href="/transfers" className="text-[0.8125rem] font-medium text-primary hover:underline">View all</Link>}
      />
      <QueryState query={latest} empty={{ title: "No transfers yet", body: "Deposits show up seconds after they reach Stellar." }}>
        {(rows) => <TransferTable rows={rows} />}
      </QueryState>
    </>
  );
}
