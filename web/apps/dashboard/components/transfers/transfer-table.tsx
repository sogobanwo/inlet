"use client";

import { useState } from "react";
import { StatusPill } from "@/components/ui/status-pill";
import { type Column, Mono, Table } from "@/components/ui/table";
import { formatAmount, middleTruncate, timeAgo } from "@/lib/format";
import type { Transfer } from "@/lib/types";
import { TransferDrawer } from "./transfer-drawer";

const columns: Column<Transfer>[] = [
  { header: "Status", cell: (t) => <StatusPill status={t.status} /> },
  {
    header: "Transaction",
    // A real button, so the row can also be opened from the keyboard.
    cell: (t) => (
      <button
        type="button"
        className="cursor-pointer font-mono text-[0.8125rem] text-primary hover:underline"
      >
        {middleTruncate(t.tx_hash)}
      </button>
    ),
  },
  { header: "Memo", cell: (t) => <Mono>{t.memo ?? "—"}</Mono> },
  { header: "From", cell: (t) => <Mono className="text-muted">{middleTruncate(t.from_address)}</Mono> },
  {
    header: "Amount",
    align: "right",
    cell: (t) => (
      <>
        <Mono>
          {formatAmount(t.amount_raw, t.asset_decimals)} {t.asset_symbol}
        </Mono>
        {!t.asset_verified && <span className="block text-xs text-err">Unverified token</span>}
      </>
    ),
  },
  {
    header: "Detected",
    align: "right",
    cell: (t) => <span className="text-xs text-muted">{timeAgo(t.created_at)}</span>,
  },
];

/** Transfers, each opening its details and proof. */
export function TransferTable({ rows }: { rows: Transfer[] }) {
  const [selected, setSelected] = useState<Transfer | null>(null);
  return (
    <>
      <Table columns={columns} rows={rows} onRowClick={setSelected} />
      {selected && <TransferDrawer transfer={selected} onClose={() => setSelected(null)} />}
    </>
  );
}
