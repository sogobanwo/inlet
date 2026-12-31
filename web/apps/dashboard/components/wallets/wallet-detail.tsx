"use client";

import { useState } from "react";
import Link from "next/link";
import { CopyButton } from "@/components/ui/copy-button";
import { StatusPill } from "@/components/ui/status-pill";
import type { Wallet } from "@/lib/sample-types";
import { cn } from "@/lib/utils";

const tabs = ["Routes", "Transfers", "Settings"] as const;
type Tab = (typeof tabs)[number];

export function WalletDetail({ wallet }: { wallet: Wallet }) {
  const [tab, setTab] = useState<Tab>("Routes");

  return (
    <div className="overflow-hidden rounded-[14px] border border-hair bg-surface">
      <div className="flex flex-wrap items-center justify-between gap-4 border-b border-hair p-5">
        <div className="flex items-center gap-3.5">
          <div className="flex h-10 w-10 items-center justify-center rounded-[10px] bg-primary-soft text-base text-primary">
            ◈
          </div>
          <div>
            <div className="text-[1.0625rem] font-semibold text-ink">{wallet.label}</div>
            <div className="mt-0.5 flex items-center gap-1.5">
              <span className="font-mono text-[0.8125rem] tabular-nums text-muted">{wallet.id}</span>
              <CopyButton value={wallet.id} />
            </div>
          </div>
        </div>
        <StatusPill status={wallet.status} />
      </div>

      <div className="px-5 pt-4">
        <div className="mb-0.5 flex border-b border-hair">
          {tabs.map((t) => (
            <button
              key={t}
              type="button"
              onClick={() => setTab(t)}
              className={cn(
                "mr-5 cursor-pointer border-none border-b-2 bg-transparent px-1 py-2.5 text-sm",
                tab === t
                  ? "border-primary font-semibold text-ink"
                  : "border-transparent font-medium text-muted",
              )}
            >
              {t}
            </button>
          ))}
        </div>
        <div className="py-5 text-[0.8125rem] leading-relaxed text-muted">
          {tab === "Routes" && (
            <span>
              This wallet has <b className="text-ink">{wallet.routeCount} active routes</b>. Manage
              memo attributions on the{" "}
              <Link href="/dashboard/routes" className="text-primary hover:underline">
                Deposit routes
              </Link>{" "}
              page.
            </span>
          )}
          {tab === "Transfers" && (
            <span>
              See deposits scoped to this wallet on the{" "}
              <Link href="/dashboard/transfers" className="text-primary hover:underline">
                Transfers
              </Link>{" "}
              page. Every transfer carries its attribution and settlement state.
            </span>
          )}
          {tab === "Settings" && (
            <span>
              Rename this wallet below. Wallets with transfer history are never deleted, so past
              transfers stay provable.
            </span>
          )}
        </div>
        {tab === "Settings" && (
          <div className="pb-5">
            <div className="flex max-w-[420px] flex-col gap-1.5">
              <span className="field-label">Wallet label</span>
              <div className="flex gap-2">
                <input
                  defaultValue={wallet.label}
                  className="flex-1 rounded-[10px] border border-line bg-bg px-[13px] py-[11px] text-[0.9375rem] text-ink outline-none focus:border-primary"
                />
                <button
                  type="button"
                  className="cursor-pointer whitespace-nowrap rounded-[9px] bg-primary px-4 py-[9px] text-sm font-medium text-primary-ink"
                >
                  Save
                </button>
              </div>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
