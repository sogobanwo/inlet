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
import { Btn, PageHeader } from "@/components/ui/kit";
import { CopyButton } from "@/components/ui/copy-button";
import { StatusPill } from "@/components/ui/status-pill";
import { crossTransfers } from "@/lib/data";
import { formatAmount, middleTruncate } from "@/lib/format";
import type { CrossTransfer, TransferStatus } from "@/lib/types";
import { TransferDrawer } from "./transfer-drawer";
import { cn } from "@/lib/utils";

const statusFilters: { label: string; value: TransferStatus | "all" }[] = [
  { label: "All", value: "all" },
  { label: "Confirmed", value: "confirmed" },
  { label: "Pending", value: "pending" },
  { label: "Failed", value: "failed" },
  { label: "Orphaned", value: "orphaned" },
];

const gridCols = "grid-cols-[0.9fr_1fr_1.2fr_0.9fr_0.9fr_0.5fr_0.9fr_0.6fr]";

export function TransfersContent({ initialQuery = "" }: { initialQuery?: string }) {
  const [status, setStatus] = useState<TransferStatus | "all">("all");
  const [query, setQuery] = useState(initialQuery);
  const [sorting, setSorting] = useState<SortingState>([]);
  const [selected, setSelected] = useState<CrossTransfer | null>(null);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return crossTransfers.filter((t) => {
      if (status !== "all" && t.status !== status) return false;
      if (
        q &&
        !(t.memo ?? "").toLowerCase().includes(q) &&
        !t.txHash.toLowerCase().includes(q) &&
        !t.tenant.toLowerCase().includes(q)
      )
        return false;
      return true;
    });
  }, [status, query]);

  const columns = useMemo<ColumnDef<CrossTransfer>[]>(
    () => [
      { header: "Status", accessorKey: "status", cell: ({ row }) => <StatusPill status={row.original.status} /> },
      { header: "Tenant", accessorKey: "tenant", cell: ({ row }) => <span className="text-[0.8125rem] text-muted">{row.original.tenant}</span> },
      {
        header: "Tx hash", accessorKey: "txHash",
        cell: ({ row }) => (
          <span className="flex items-center gap-2">
            <span className="font-mono text-[0.8125rem] tabular-nums text-ink">{middleTruncate(row.original.txHash)}</span>
            <CopyButton value={row.original.txHash} />
          </span>
        ),
      },
      {
        header: "Memo", accessorKey: "memo",
        cell: ({ row }) =>
          row.original.memo ? (
            <span className="font-mono text-[0.8125rem] text-primary">{row.original.memo}</span>
          ) : (
            <span className="text-neutral">—</span>
          ),
      },
      {
        header: "Amount", accessorKey: "amountRaw", meta: { align: "right" },
        sortingFn: (a, b) => (BigInt(a.original.amountRaw) < BigInt(b.original.amountRaw) ? -1 : 1),
        cell: ({ row }) => (
          <span className="font-mono text-[0.8125rem] tabular-nums text-ink">
            {formatAmount(row.original.amountRaw, row.original.assetDecimals)}
          </span>
        ),
      },
      { header: "Asset", accessorKey: "assetSymbol", cell: ({ row }) => <span className="text-xs text-muted">{row.original.assetSymbol}</span> },
      {
        header: "Block", accessorKey: "blockHeight", meta: { align: "right" },
        cell: ({ row }) => (
          <span className="font-mono text-[0.8125rem] tabular-nums text-muted">
            {row.original.blockHeight.toLocaleString()}
          </span>
        ),
      },
      { header: "Time", accessorKey: "age", meta: { align: "right" }, enableSorting: false, cell: ({ row }) => <span className="text-xs text-muted">{row.original.age}</span> },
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

  return (
    <>
      <PageHeader
        title="Transfers"
        sub="Cross-tenant lookup for support. Read-first: opening a transfer is recorded in the audit log."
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
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="memo, tx hash, or tenant…"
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
        {table.getRowModel().rows.map((row) => (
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
        ))}
      </div>
      <div className="text-[0.8125rem] text-muted">
        Showing <b className="text-ink">{filtered.length}</b> of{" "}
        <b className="text-ink">{filtered.length}</b> · cross-tenant
      </div>

      <TransferDrawer transfer={selected} onClose={() => setSelected(null)} />
    </>
  );
}
