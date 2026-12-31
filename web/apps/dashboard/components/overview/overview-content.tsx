"use client";

import Link from "next/link";
import { GetStarted } from "@/components/overview/get-started";
import { TransferTable } from "@/components/transfers/transfer-table";
import { Btn, PageHeader } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { useProofBatches, useTransfers, useVolume, useWallets } from "@/lib/api";
import { formatAmount } from "@/lib/format";
import { stellar } from "@/lib/stellar";

export function OverviewContent() {
  const transfers = useTransfers({ limit: 8 });
  const volume = useVolume();
  const batches = useProofBatches();
  const wallets = useWallets();

  const total = (n: number[] | undefined) => n?.reduce((a, b) => a + b, 0);
  const stats: { label: string; value: string | number | undefined; note: string }[] = [
    {
      label: "Deposits",
      value: volume.data && total(volume.data.map((v) => v.transfers_24h)),
      note: "last 24 hours",
    },
    // One tile per asset: amounts in different assets cannot be added up.
    ...(volume.data ?? []).map((v) => ({
      label: `${v.symbol} received`,
      value: formatAmount(v.volume_raw_24h, v.decimals),
      note: "last 24 hours",
    })),
    {
      label: "Provable deposits",
      value: total(
        batches.data?.filter((b) => b.anchor_contract).map((b) => b.transfer_ids.length),
      ),
      note: `published on ${stellar.networkName}, latest 50 batches`,
    },
    {
      label: "Active routes",
      value: total(wallets.data?.map((w) => w.deposit_routes.filter((r) => r.active).length)),
      note: "addresses and memos you can share",
    },
  ];

  return (
    <>
      <GetStarted />
      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 nav:grid-cols-4">
        {stats.map((s) => (
          <div key={s.label} className="rounded-xl border border-hair bg-surface px-[18px] py-4">
            <div className="field-label mb-2.5 normal-case tracking-[0.04em]">{s.label}</div>
            <div className="font-mono text-[1.625rem] font-medium leading-none tabular-nums text-ink">
              {s.value ?? "—"}
            </div>
            <div className="mt-2 text-xs text-muted">{s.note}</div>
          </div>
        ))}
      </div>

      <PageHeader
        title="Latest deposits"
        sub="Open one to verify it on Stellar."
        action={
          <Link href="/dashboard/transfers" className="text-[0.8125rem] font-medium text-primary hover:underline">
            View all
          </Link>
        }
      />
      <QueryState
        query={transfers}
        empty={{
          title: "No deposits yet",
          body: "Create a wallet and a deposit route, then send to its address with its memo.",
          action: (
            <Link href="/dashboard/wallets">
              <Btn tabIndex={-1}>Create a wallet</Btn>
            </Link>
          ),
        }}
      >
        {(rows) => <TransferTable rows={rows} />}
      </QueryState>
    </>
  );
}
