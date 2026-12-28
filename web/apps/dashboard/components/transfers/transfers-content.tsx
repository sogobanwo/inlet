"use client";

import { useState } from "react";
import { Btn, PageHeader, inputClass } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { PAGE_SIZE, useTransfers } from "@/lib/api";
import type { TransferStatus } from "@/lib/types";
import { cn } from "@/lib/utils";
import { FindDeposit } from "./find-deposit";
import { TransferTable } from "./transfer-table";

const statuses: { label: string; value?: TransferStatus }[] = [
  { label: "All" },
  { label: "Confirmed", value: "confirmed" },
  { label: "Pending", value: "pending" },
  { label: "Failed", value: "failed" },
  { label: "Orphaned", value: "orphaned" },
];

export function TransfersContent({ initialMemo }: { initialMemo: string }) {
  const [status, setStatus] = useState<TransferStatus>();
  const [memo, setMemo] = useState(initialMemo);
  const [page, setPage] = useState(0);
  const query = useTransfers({ status, memo: memo.trim(), page });

  const filtered = Boolean(status || memo.trim());
  const clear = () => {
    setStatus(undefined);
    setMemo("");
    setPage(0);
  };

  return (
    <>
      <PageHeader
        title="Transfers"
        sub="Deposits credited to your routes. New ones appear by themselves."
        action={<FindDeposit />}
      />

      <div className="flex flex-wrap items-center gap-2">
        {statuses.map((s) => (
          <button
            key={s.label}
            type="button"
            aria-pressed={status === s.value}
            onClick={() => {
              setStatus(s.value);
              setPage(0);
            }}
            className={cn(
              "cursor-pointer rounded-lg border px-3 py-[7px] text-[0.8125rem]",
              status === s.value
                ? "border-primary bg-primary-soft text-primary"
                : "border-line bg-surface text-muted hover:text-ink",
            )}
          >
            {s.label}
          </button>
        ))}
        <input
          value={memo}
          onChange={(e) => {
            setMemo(e.target.value);
            setPage(0);
          }}
          aria-label="Exact memo"
          placeholder="Exact memo"
          className={cn(inputClass, "min-w-[160px] flex-1 py-[7px] font-mono text-[0.8125rem]")}
        />
      </div>

      <QueryState
        query={query}
        empty={
          filtered || page > 0
            ? {
                title: "No matching transfers",
                body: "The memo has to match exactly.",
                action: (
                  <Btn variant="secondary" onClick={clear}>
                    Clear filters
                  </Btn>
                ),
              }
            : {
                title: "No deposits yet",
                body: "Create a deposit route, then send to its address with its memo.",
              }
        }
      >
        {(rows) => <TransferTable rows={rows} />}
      </QueryState>

      {(page > 0 || query.data?.length === PAGE_SIZE) && (
        <div className="flex items-center justify-end gap-2 text-[0.8125rem] text-muted">
          <span className="mr-2">Page {page + 1}</span>
          <Btn variant="secondary" disabled={page === 0} onClick={() => setPage(page - 1)}>
            Previous
          </Btn>
          <Btn
            variant="secondary"
            disabled={query.data?.length !== PAGE_SIZE}
            onClick={() => setPage(page + 1)}
          >
            Next
          </Btn>
        </div>
      )}
    </>
  );
}
