"use client";

import { useMemo, useState } from "react";
import {
  type ColumnDef,
  type SortingState,
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  useReactTable,
} from "@tanstack/react-table";
import { useEnv } from "@/components/providers/env-provider";
import { Btn, PageHeader, SkeletonRows, StateCard } from "@/components/ui/kit";
import { CopyButton } from "@/components/ui/copy-button";
import { StatusPill } from "@/components/ui/status-pill";
import { getData } from "@/lib/data";
import { formatAmount, middleTruncate } from "@/lib/format";
import type { Transfer, TransferStatus } from "@/lib/types";
import { TransferDrawer } from "./transfer-drawer";
import { cn } from "@/lib/utils";

const statusFilters: { label: string; value: TransferStatus | "all" }[] = [
  { label: "All", value: "all" },
  { label: "Confirmed", value: "confirmed" },
  { label: "Pending", value: "pending" },
  { label: "Failed", value: "failed" },
  { label: "Orphaned", value: "orphaned" },
];

export function TransfersContent({ initialQuery = "" }: { initialQuery?: string }) {
  const { env } = useEnv();
  const { transfers } = getData(env);

  const [status, setStatus] = useState<TransferStatus | "all">("all");
  const [memoQuery, setMemoQuery] = useState(initialQuery);
  const [sorting, setSorting] = useState<SortingState>([]);
  const [selected, setSelected] = useState<Transfer | null>(null);

  const filtered = useMemo(() => {
    const q = memoQuery.trim().toLowerCase();
    return transfers.filter((t) => {
      if (status !== "all" && t.status !== status) return false;
      if (q && !(t.memo ?? "").toLowerCase().includes(q) && !t.txHash.toLowerCase().includes(q))
        return false;
      return true;
    });
  }, [transfers, status, memoQuery]);

  const columns = useMemo<ColumnDef<Transfer>[]>(
    () => [
      {
        header: "Status",
        accessorKey: "status",
        cell: ({ row }) => <StatusPill status={row.original.status} />,
      },
      {
        header: "Tx hash",
        accessorKey: "txHash",
        cell: ({ row }) => (
          <span className="flex items-center gap-2">
            <span className="font-mono text-[0.8125rem] tabular-nums text-ink">
              {middleTruncate(row.original.txHash)}
            </span>
            <CopyButton value={row.original.txHash} />
          </span>
        ),
      },
      {
        header: "Memo",
        accessorKey: "memo",
        cell: ({ row }) =>
          row.original.memo ? (
            <span className="font-mono text-[0.8125rem] tabular-nums text-primary">
              {row.original.memo}
            </span>
          ) : (
            <span className="text-neutral">—</span>
          ),
      },
      {
        header: "From",
        accessorKey: "fromAddress",
        cell: ({ row }) => (
          <span className="font-mono text-[0.8125rem] tabular-nums text-muted">
            {middleTruncate(row.original.fromAddress)}
          </span>
        ),
      },
      {
        header: "Amount",
        accessorKey: "amountRaw",
        meta: { align: "right" },
        sortingFn: (a, b) =>
          BigInt(a.original.amountRaw) < BigInt(b.original.amountRaw) ? -1 : 1,
        cell: ({ row }) => (
          <span className="font-mono text-[0.8125rem] tabular-nums text-ink">
            {formatAmount(row.original.amountRaw, row.original.assetDecimals)}
          </span>
        ),
      },
      {
        header: "Asset",
        accessorKey: "assetSymbol",
        cell: ({ row }) => <span className="text-xs text-muted">{row.original.assetSymbol}</span>,
      },
      {
        header: "Conf",
        id: "conf",
        meta: { align: "right" },
        cell: ({ row }) => (
          <span className="font-mono text-[0.8125rem] tabular-nums text-muted">
            {row.original.confirmations > 0
              ? `${row.original.confirmations}/${row.original.requiredConfirmations}`
              : "—"}
          </span>
        ),
      },
      {
        header: "Block",
        accessorKey: "blockHeight",
        meta: { align: "right" },
        cell: ({ row }) => (
          <span className="font-mono text-[0.8125rem] tabular-nums text-muted">
            {row.original.blockHeight?.toLocaleString() ?? "—"}
          </span>
        ),
      },
      {
        header: "Time",
        accessorKey: "age",
        meta: { align: "right" },
        enableSorting: false,
        cell: ({ row }) => <span className="text-xs text-muted">{row.original.age}</span>,
      },
    ],
    [],
  );

  // TanStack Table manages its own state, so skipping compiler memoization here is safe.
  // eslint-disable-next-line react-hooks/incompatible-library
  const table = useReactTable({
    data: filtered,
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  });

  const gridCols =
    "grid-cols-[0.9fr_1.2fr_0.9fr_1fr_0.9fr_0.5fr_0.5fr_0.9fr_0.6fr]";

  const clearFilters = () => {
    setStatus("all");
    setMemoQuery("");
  };

  return (
    <>
      <PageHeader
        title="Transfers"
        sub="Every deposit Inlet has detected, with its attribution and settlement state."
        action={<Btn variant="secondary">Export CSV</Btn>}
      />

      <div className="flex flex-wrap items-center gap-2">
        {statusFilters.map((f) => (
          <button
            key={f.value}
            type="button"
            onClick={() => setStatus(f.value)}
            className={cn(
              "cursor-pointer rounded-lg border px-3 py-[7px] text-[0.8125rem]",
              status === f.value
                ? "border-primary bg-primary-soft text-primary"
                : "border-line bg-surface text-muted hover:text-ink",
            )}
          >
            {f.label}
          </button>
        ))}
        <div className="mx-1 h-[22px] w-px bg-hair" />
        <div className="flex h-[34px] min-w-[160px] flex-1 items-center gap-2 rounded-lg border border-line bg-bg px-3">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="var(--muted)" strokeWidth="2" strokeLinecap="round">
            <circle cx="11" cy="11" r="8" />
            <path d="m21 21-4.3-4.3" />
          </svg>
          <input
            value={memoQuery}
            onChange={(e) => setMemoQuery(e.target.value)}
            placeholder="memo or tx hash…"
            className="flex-1 border-none bg-transparent font-mono text-[0.8125rem] text-ink outline-none"
          />
        </div>
      </div>

      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className={cn("grid gap-3 border-b border-hair px-4 py-[11px]", gridCols)}>
          {table.getHeaderGroups()[0].headers.map((header) => {
            const align = (header.column.columnDef.meta as { align?: string })?.align;
            const canSort = header.column.getCanSort();
            return (
              <button
                key={header.id}
                type="button"
                disabled={!canSort}
                onClick={header.column.getToggleSortingHandler()}
                className={cn(
                  "th-label flex items-center gap-1",
                  align === "right" && "justify-end",
                  canSort && "cursor-pointer hover:text-ink",
                )}
              >
                {flexRender(header.column.columnDef.header, header.getContext())}
                {{ asc: " ↑", desc: " ↓" }[header.column.getIsSorted() as string] ?? ""}
              </button>
            );
          })}
        </div>

        {table.getRowModel().rows.length === 0 ? (
          <div className="p-6">
            <StateCard
              title="No results"
              body="No transfers match these filters. Try widening the search or clearing the memo filter."
              action={
                <Btn variant="secondary" onClick={clearFilters}>
                  Clear filters
                </Btn>
              }
            />
          </div>
        ) : (
          table.getRowModel().rows.map((row) => (
            <button
              key={row.id}
              type="button"
              onClick={() => setSelected(row.original)}
              className={cn(
                "grid w-full items-center gap-3 border-b border-hair px-4 py-[13px] text-left transition-colors last:border-b-0 hover:bg-[var(--hover)]",
                gridCols,
              )}
            >
              {row.getVisibleCells().map((cell) => {
                const align = (cell.column.columnDef.meta as { align?: string })?.align;
                return (
                  <span key={cell.id} className={cn(align === "right" && "flex justify-end")}>
                    {flexRender(cell.column.columnDef.cell, cell.getContext())}
                  </span>
                );
              })}
            </button>
          ))
        )}
      </div>

      <div className="flex items-center justify-between gap-4 text-[0.8125rem] text-muted">
        <span>
          Showing <b className="text-ink">1–{filtered.length}</b> of{" "}
          <b className="text-ink">{filtered.length}</b>
        </span>
        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled
            className="rounded-[7px] border border-line bg-surface px-[11px] py-1.5 text-[0.8125rem] text-muted opacity-50"
          >
            ‹ Prev
          </button>
          <button
            type="button"
            disabled
            className="rounded-[7px] border border-line bg-surface px-[11px] py-1.5 text-[0.8125rem] text-muted opacity-50"
          >
            Next ›
          </button>
          <span className="ml-2">50 / page</span>
        </div>
      </div>

      <StatesReference />

      <TransferDrawer transfer={selected} onClose={() => setSelected(null)} />
    </>
  );
}

/** The four table states plus the loading skeleton, per the design spec. */
function StatesReference() {
  return (
    <>
      <div className="mt-2 flex items-center gap-3">
        <span className="th-label">Table states reference</span>
        <div className="h-px flex-1 bg-hair" />
      </div>
      <div className="flex flex-wrap gap-3.5">
        <StateCard
          title="No transfers yet"
          body="Send a sandbox test deposit to see it arrive here live."
          action={<Btn>Send test deposit</Btn>}
        />
        <StateCard
          title="No results"
          body="No transfers match these filters. Try widening the date range or clearing the memo search."
          action={<Btn variant="secondary">Clear filters</Btn>}
        />
        <StateCard
          title="Couldn't load transfers"
          body="Something went wrong on our side. Your data is safe."
          action={<Btn variant="secondary">Retry</Btn>}
        />
      </div>
      <div>
        <div className="mb-2 text-xs text-muted">Loading skeleton</div>
        <SkeletonRows rows={4} />
      </div>
    </>
  );
}
