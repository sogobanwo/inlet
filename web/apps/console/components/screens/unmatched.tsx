"use client";

import { useState } from "react";
import { useMember } from "@/components/providers/member-provider";
import { useToast } from "@/components/providers/toast-provider";
import { Drawer } from "@/components/ui/drawer";
import { Btn, Field, KvRow, PageHeader, inputClass } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { type Column, Mono, Table } from "@/components/ui/table";
import { Money, OnChain } from "@/components/ui/value";
import { useCredit, useRoutesFor, useUnmatched, useWriteOff } from "@/lib/api";
import { formatDate, timeAgo } from "@/lib/format";
import type { Unmatched } from "@/lib/types";

function reason(item: Unmatched): string {
  if (item.muxed_id && item.muxed_id !== item.memo) {
    return `The address names customer ${item.muxed_id}, but the memo names ${item.memo ?? "nobody"}.`;
  }
  return item.memo ? `No customer has the memo ${item.memo}.` : "It was sent without a memo.";
}

const columns: Column<Unmatched & { id: string }>[] = [
  {
    header: "Why",
    cell: (t) => (
      <button type="button" className="cursor-pointer text-left text-primary hover:underline">{reason(t)}</button>
    ),
  },
  {
    header: "Amount",
    align: "right",
    cell: (t) => <Money raw={t.amount_raw} decimals={t.asset_decimals} symbol={t.symbol} verified={t.asset_verified} />,
  },
  { header: "Transaction", cell: (t) => <OnChain kind="tx" id={t.tx_hash} /> },
  { header: "From", cell: (t) => <OnChain kind="account" id={t.from_address} /> },
  { header: "Arrived", align: "right", cell: (t) => <span className="text-xs text-muted">{timeAgo(t.created_at)}</span> },
];

export function UnmatchedScreen() {
  const queue = useUnmatched();
  const [selected, setSelected] = useState<Unmatched | null>(null);
  return (
    <>
      <PageHeader title="Unmatched deposits" sub="Money that arrived without saying who it's for. Find the owner, or write it off." />
      <QueryState query={queue} empty={{ title: "Every deposit has an owner", body: "Deposits with a missing or wrong memo will show up here." }}>
        {(rows) => <Table columns={columns} rows={rows.map((r) => ({ ...r, id: r.transaction_id }))} onRowClick={setSelected} />}
      </QueryState>
      {selected && <ResolveDrawer item={selected} onClose={() => setSelected(null)} />}
    </>
  );
}

function ResolveDrawer({ item, onClose }: { item: Unmatched; onClose: () => void }) {
  const { canOperate } = useMember();
  return (
    <Drawer open onClose={onClose} width={560} header={<h2 className="font-semibold text-ink">Whose deposit is this?</h2>}>
      <p className="mb-4 text-sm text-ink">{reason(item)}</p>
      {!item.asset_verified && (
        <p role="alert" className="mb-4 rounded-xl border border-err bg-err-soft px-4 py-3 text-sm text-ink">
          Anyone can issue a token called {item.symbol}, and nobody has approved this one. Check it under Tokens first.
        </p>
      )}
      <KvRow k="amount"><Money raw={item.amount_raw} decimals={item.asset_decimals} symbol={item.symbol} verified={item.asset_verified} /></KvRow>
      <KvRow k="transaction"><OnChain kind="tx" id={item.tx_hash} /></KvRow>
      <KvRow k="from"><OnChain kind="account" id={item.from_address} /></KvRow>
      <KvRow k="to"><OnChain kind="account" id={item.address} /></KvRow>
      <KvRow k="memo"><Mono>{item.memo ? `${item.memo} (${item.memo_type})` : "None"}</Mono></KvRow>
      <KvRow k="arrived"><Mono>{formatDate(item.created_at)}</Mono></KvRow>
      {canOperate ? <Decide item={item} onDone={onClose} /> : <p className="mt-6 text-sm text-muted">Your role can&apos;t resolve deposits.</p>}
    </Drawer>
  );
}

function Decide({ item, onDone }: { item: Unmatched; onDone: () => void }) {
  const toast = useToast();
  const [search, setSearch] = useState("");
  const [routeId, setRouteId] = useState("");
  const [note, setNote] = useState("");
  const routes = useRoutesFor(item.transaction_id, search.trim());
  const credit = useCredit();
  const writeOff = useWriteOff();
  const chosen = routes.data?.find((r) => r.id === routeId);
  const busy = credit.isPending || writeOff.isPending;
  const finish = (message: string) => ({
    onSuccess: () => {
      toast(message);
      onDone();
    },
  });

  return (
    <>
      <h3 className="mt-7 mb-3 font-semibold text-ink">Credit a customer</h3>
      <input
        type="search"
        aria-label="Find a customer"
        placeholder="Customer email, wallet name or memo"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        className={`${inputClass} w-full`}
      />
      <fieldset className="mt-3 flex max-h-72 flex-col gap-2 overflow-y-auto">
        <legend className="sr-only">Customer wallets</legend>
        {routes.data?.map((r) => (
          <label key={r.id} className="flex cursor-pointer items-center gap-3 rounded-[10px] border border-hair bg-surface px-3.5 py-2.5 has-checked:border-primary">
            <input type="radio" name="route" checked={routeId === r.id} onChange={() => setRouteId(r.id)} />
            <span className="min-w-0">
              <span className="block text-sm break-words text-ink">{r.wallet_label || "Unnamed wallet"}{!r.active && " (route turned off)"}</span>
              <span className="block text-xs break-words text-muted">{r.customer_email}, memo {r.memo ?? "none"}</span>
            </span>
          </label>
        ))}
        {routes.data?.length === 0 && <p className="text-sm text-muted">No customer of this address matches that.</p>}
      </fieldset>
      {credit.error && <p role="alert" className="mt-3 text-[0.8125rem] text-err">{credit.error.message}</p>}
      <Btn
        className="mt-3 disabled:opacity-50"
        disabled={!chosen || busy}
        onClick={() => credit.mutate({ item, routeId }, finish("Deposit credited"))}
      >
        {chosen ? `Credit ${chosen.wallet_label || chosen.customer_email}` : "Choose a customer"}
      </Btn>

      <details className="mt-7 border-t border-hair pt-4">
        <summary className="cursor-pointer text-sm font-medium text-ink">Write it off instead</summary>
        <form
          className="mt-3 flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            writeOff.mutate({ item, note: note.trim() }, finish("Deposit written off"));
          }}
        >
          <p className="text-sm text-muted">Nobody gets credited, and this can&apos;t be undone.</p>
          <Field label="Why">
            <textarea required rows={2} value={note} onChange={(e) => setNote(e.target.value)} className={inputClass} />
          </Field>
          {writeOff.error && <p role="alert" className="text-[0.8125rem] text-err">{writeOff.error.message}</p>}
          <Btn type="submit" variant="danger" className="self-start disabled:opacity-50" disabled={busy || !note.trim()}>Write off</Btn>
        </form>
      </details>
    </>
  );
}
