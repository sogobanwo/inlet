"use client";

import { useState } from "react";
import { useMember } from "@/components/providers/member-provider";
import { useToast } from "@/components/providers/toast-provider";
import { FormDialog } from "@/components/ui/form-dialog";
import { Btn, Field, PageHeader, inputClass } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { StatusPill } from "@/components/ui/status-pill";
import { type Column, Mono, Table } from "@/components/ui/table";
import { OnChain } from "@/components/ui/value";
import { useAddAddress, useAddresses, useChains, useStopAddress } from "@/lib/api";
import { formatDate } from "@/lib/format";
import type { Address } from "@/lib/types";

export function AddressesScreen() {
  const { canOperate } = useMember();
  const addresses = useAddresses();
  const [adding, setAdding] = useState(false);
  const [stopping, setStopping] = useState<Address | null>(null);

  const columns: Column<Address>[] = [
    { header: "Address", cell: (a) => <OnChain kind="account" id={a.address} /> },
    { header: "Status", cell: (a) => <StatusPill status={a.active ? "watching" : "stopped"} /> },
    { header: "Active memos", align: "right", cell: (a) => <Mono>{a.route_count}</Mono> },
    { header: "Added", align: "right", cell: (a) => <span className="text-xs text-muted">{formatDate(a.created_at)}</span> },
    {
      header: "Action",
      align: "right",
      cell: (a) => canOperate && a.active && (
        <Btn variant="danger" className="px-3 py-1.5 text-[0.8125rem]" onClick={() => setStopping(a)}>Stop watching</Btn>
      ),
    },
  ];

  return (
    <>
      <PageHeader
        title="Deposit addresses"
        sub="The Stellar addresses Inlet watches. New customers get the newest one."
        action={canOperate && <Btn onClick={() => setAdding(true)}>Add address</Btn>}
      />
      <QueryState query={addresses} empty={{ title: "Not watching anything", body: "Add the address where customers should send deposits." }}>
        {(rows) => <Table columns={columns} rows={rows} />}
      </QueryState>
      {adding && <AddAddress onClose={() => setAdding(false)} />}
      {stopping && <StopAddress address={stopping} onClose={() => setStopping(null)} />}
    </>
  );
}

function AddAddress({ onClose }: { onClose: () => void }) {
  const toast = useToast();
  const add = useAddAddress();
  const stellar = useChains().data?.[0];
  const [address, setAddress] = useState("");
  return (
    <FormDialog
      title="Add a deposit address"
      sub="New customers will be told to pay here. Current ones keep the address they have."
      submitLabel="Add address"
      pending={add.isPending || !stellar}
      error={add.error}
      onClose={onClose}
      onSubmit={() =>
        stellar &&
        add.mutate({ chain_id: stellar.chain_id, address: address.trim() }, {
          onSuccess: () => {
            toast("Address added");
            onClose();
          },
        })
      }
    >
      <Field label="Stellar address">
        <input
          required
          pattern="\s*G[A-Z2-7]{55}\s*"
          title="A Stellar address starts with G and has 56 characters"
          value={address}
          onChange={(e) => setAddress(e.target.value)}
          className={`${inputClass} font-mono text-[0.8125rem]`}
        />
      </Field>
      <p className="mt-3 text-[0.8125rem] text-muted">
        To take USDC or EURC, the address must hold a trustline to each. Never paste its secret key here.
      </p>
    </FormDialog>
  );
}

function StopAddress({ address, onClose }: { address: Address; onClose: () => void }) {
  const toast = useToast();
  const stop = useStopAddress();
  return (
    <FormDialog
      title="Stop watching this address?"
      sub={`Deposits to it will go unnoticed. ${address.route_count} active ${address.route_count === 1 ? "memo uses" : "memos use"} it.`}
      submitLabel="Stop watching"
      pending={stop.isPending}
      error={stop.error}
      onClose={onClose}
      onSubmit={() =>
        stop.mutate(address.id, {
          onSuccess: () => {
            toast("Stopped watching");
            onClose();
          },
        })
      }
    >
      <p className="font-mono text-[0.8125rem] break-all text-ink">{address.address}</p>
    </FormDialog>
  );
}
