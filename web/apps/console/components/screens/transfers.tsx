"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Btn, PageHeader, inputClass } from "@/components/ui/kit";
import { Pager } from "@/components/ui/pager";
import { QueryState } from "@/components/ui/query-state";
import { StatusPill } from "@/components/ui/status-pill";
import { type Column, Mono, Table } from "@/components/ui/table";
import { Money, OnChain } from "@/components/ui/value";
import { useTransfers } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import type { Transfer } from "@/lib/types";

const columns: Column<Transfer>[] = [
  { header: "Status", cell: (t) => <StatusPill status={t.status} /> },
  {
    header: "Customer",
    cell: (t) =>
      t.routed ? (
        <>
          <span className="block text-ink">{t.wallet_label || "Unnamed wallet"}</span>
          <span className="block text-xs text-muted">{t.customer_email}</span>
        </>
      ) : (
        <span className="text-warn">Nobody yet</span>
      ),
  },
  {
    header: "Amount",
    align: "right",
    cell: (t) => <Money raw={t.amount_raw} decimals={t.asset_decimals} symbol={t.asset_symbol} verified={t.asset_verified} />,
  },
  { header: "Memo", cell: (t) => <Mono>{t.memo ?? "None"}</Mono> },
  { header: "Transaction", cell: (t) => <OnChain kind="tx" id={t.tx_hash} /> },
  { header: "From", cell: (t) => <OnChain kind="account" id={t.from_address} /> },
  { header: "Arrived", align: "right", cell: (t) => <span className="text-xs text-muted">{timeAgo(t.created_at)}</span> },
];

export const TransferTable = ({ rows }: { rows: Transfer[] }) => <Table columns={columns} rows={rows} />;

export function TransfersScreen({ q }: { q: string }) {
  const router = useRouter();
  const [status, setStatus] = useState("");
  const [page, setPage] = useState(0);
  const transfers = useTransfers({ q, status, page });
  return (
    <>
      <PageHeader
        title={q ? "Search results" : "Transfers"}
        sub={q ? `Exact matches for ${q}` : "Every deposit, for every customer."}
        action={
          <div className="flex flex-wrap items-center gap-2.5">
            {q && <Btn variant="secondary" onClick={() => router.push("/transfers")}>Show all</Btn>}
            <select
              aria-label="Status"
              value={status}
              onChange={(e) => {
                setStatus(e.target.value);
                setPage(0);
              }}
              className={`${inputClass} py-2 text-sm`}
            >
              <option value="">Any status</option>
              <option value="pending">Pending</option>
              <option value="confirmed">Confirmed</option>
              <option value="failed">Failed</option>
              <option value="orphaned">Orphaned</option>
            </select>
          </div>
        }
      />
      <QueryState
        query={transfers}
        empty={q
          ? { title: "Nothing matches", body: "Search needs the full hash, memo, address or email." }
          : { title: "No transfers here", body: "Deposits show up seconds after they reach Stellar." }}
      >
        {(rows) => <TransferTable rows={rows} />}
      </QueryState>
      <Pager page={page} count={transfers.data?.length ?? 0} onPage={setPage} />
    </>
  );
}
