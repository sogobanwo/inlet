"use client";

import { useState } from "react";
import { useMember } from "@/components/providers/member-provider";
import { useToast } from "@/components/providers/toast-provider";
import { FormDialog } from "@/components/ui/form-dialog";
import { Btn, Card, Field, KvRow, PageHeader, inputClass } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { StatusPill } from "@/components/ui/status-pill";
import { type Column, Mono, Table } from "@/components/ui/table";
import { duration } from "@/components/ui/value";
import { useChains, useHaltChain, useResumeChain, useWebhookHealth } from "@/lib/api";
import type { ChainHealth, WebhookHealth } from "@/lib/types";

const webhookColumns: Column<WebhookHealth & { id: string }>[] = [
  {
    header: "Endpoint",
    cell: (w) => (
      <>
        <span className="block max-w-[26rem] overflow-hidden text-ellipsis text-ink">{w.url}</span>
        <span className="block text-xs text-muted">{w.owner_email}</span>
      </>
    ),
  },
  { header: "Status", cell: (w) => <StatusPill status={w.active ? "active" : "inactive"} /> },
  { header: "Delivered", align: "right", cell: (w) => <Mono>{w.delivered}</Mono> },
  { header: "Waiting", align: "right", cell: (w) => <Mono>{w.pending}</Mono> },
  { header: "Failed", align: "right", cell: (w) => <Mono className={w.failed > 0 ? "text-err" : undefined}>{w.failed}</Mono> },
  {
    header: "Oldest waiting",
    align: "right",
    cell: (w) => <Mono>{w.oldest_pending_age_seconds === undefined ? "None" : duration(w.oldest_pending_age_seconds)}</Mono>,
  },
];

export function HealthScreen() {
  const chains = useChains();
  const webhooks = useWebhookHealth();
  return (
    <>
      <PageHeader title="Network" sub="Whether Inlet is keeping up with new payments." />
      <QueryState query={chains} empty={{ title: "No active network", body: "Inlet isn't set up to watch any network." }}>
        {(rows) => rows.map((c) => <Chain key={c.chain_id} chain={c} />)}
      </QueryState>
      <PageHeader title="Webhooks" sub="Whether customers are getting the messages Inlet sends them." />
      <QueryState query={webhooks} empty={{ title: "No webhook endpoints", body: "Customers add these in their dashboard." }}>
        {(rows) => <Table columns={webhookColumns} rows={rows.map((w) => ({ ...w, id: w.endpoint_id }))} />}
      </QueryState>
    </>
  );
}

function Chain({ chain }: { chain: ChainHealth }) {
  const { canOperate } = useMember();
  const toast = useToast();
  const resume = useResumeChain();
  const [halting, setHalting] = useState(false);
  const halted = chain.sync_status === "halted";
  return (
    <Card className="p-5">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <h2 className="font-semibold text-ink capitalize">{chain.name}</h2>
          <StatusPill status={chain.sync_status} />
        </div>
        {canOperate && (halted ? (
          <Btn disabled={resume.isPending} onClick={() => resume.mutate(chain.chain_id, { onSuccess: () => toast("Reading payments again") })}>
            Start reading again
          </Btn>
        ) : (
          <Btn variant="danger" onClick={() => setHalting(true)}>Stop reading payments</Btn>
        ))}
      </div>
      {resume.error && <p role="alert" className="mb-3 text-[0.8125rem] text-err">{resume.error.message}</p>}
      {chain.last_error && <p className="mb-3 text-sm break-words text-err">{chain.last_error}</p>}
      <KvRow k="last ledger read"><Mono>{chain.last_processed_height}</Mono></KvRow>
      <KvRow k="read"><Mono>{duration(chain.cursor_age_seconds)} ago</Mono></KvRow>
      <KvRow k="transfers waiting to confirm"><Mono>{chain.pending_transfers}</Mono></KvRow>
      <KvRow k="unmatched deposits"><Mono>{chain.unrouted_transfers}</Mono></KvRow>
      {halting && <HaltDialog chain={chain} onClose={() => setHalting(false)} />}
    </Card>
  );
}

function HaltDialog({ chain, onClose }: { chain: ChainHealth; onClose: () => void }) {
  const toast = useToast();
  const halt = useHaltChain();
  const [reason, setReason] = useState("");
  return (
    <FormDialog
      title="Stop reading payments?"
      sub="No customer will hear about new deposits until you start again. Inlet then catches up on what it missed."
      submitLabel="Stop reading"
      pending={halt.isPending}
      error={halt.error}
      onClose={onClose}
      onSubmit={() =>
        halt.mutate({ id: chain.chain_id, reason: reason.trim() }, {
          onSuccess: () => {
            toast("Stopped reading payments");
            onClose();
          },
        })
      }
    >
      <Field label="Why">
        <input required value={reason} onChange={(e) => setReason(e.target.value)} className={inputClass} />
      </Field>
    </FormDialog>
  );
}
