"use client";

import { useState } from "react";
import Link from "next/link";
import { useEnv } from "@/components/providers/env-provider";
import { CopyButton } from "@/components/ui/copy-button";
import { FormDialog } from "@/components/ui/form-dialog";
import { Btn, Field, PageHeader, inputClass } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { type Column, Mono, Table } from "@/components/ui/table";
import { useCreateWallet, useWallets } from "@/lib/api";
import { formatDate, middleTruncate } from "@/lib/format";
import type { Wallet } from "@/lib/types";

const columns: Column<Wallet>[] = [
  { header: "Label", cell: (w) => <span className="font-medium text-ink">{w.label || "Unnamed"}</span> },
  {
    header: "Wallet ID",
    cell: (w) => (
      <span className="flex items-center gap-2">
        <Mono>{middleTruncate(w.id, 8, 4)}</Mono>
        <CopyButton value={w.id} />
      </span>
    ),
  },
  {
    header: "Active routes",
    align: "right",
    cell: (w) => (
      <Link href="/dashboard/routes" className="font-mono text-primary hover:underline">
        {w.deposit_routes.filter((r) => r.active).length}
      </Link>
    ),
  },
  {
    header: "Created",
    align: "right",
    cell: (w) => <span className="text-xs text-muted">{formatDate(w.created_at)}</span>,
  },
];

export function WalletsContent() {
  const { readOnly } = useEnv();
  const wallets = useWallets();
  const create = useCreateWallet();
  const [creating, setCreating] = useState(false);
  const [label, setLabel] = useState("");

  const open = () => {
    create.reset();
    setLabel("");
    setCreating(true);
  };
  const button = readOnly ? undefined : <Btn onClick={open}>Create wallet</Btn>;

  return (
    <>
      <PageHeader
        title="Wallets"
        sub="A wallet groups deposit routes, for example one per customer or product."
        action={button}
      />
      <QueryState
        query={wallets}
        empty={{ title: "No wallets yet", body: "Create one, then add a deposit route to it.", action: button }}
      >
        {(rows) => <Table columns={columns} rows={rows} />}
      </QueryState>

      {creating && (
        <FormDialog
          title="Create wallet"
          sub="Give it a name your team will recognize."
          submitLabel="Create wallet"
          pending={create.isPending}
          error={create.error}
          onSubmit={() => create.mutate(label.trim(), { onSuccess: () => setCreating(false) })}
          onClose={() => setCreating(false)}
        >
          <Field label="Label">
            <input
              required
              maxLength={255}
              value={label}
              onChange={(e) => setLabel(e.target.value)}
              placeholder="Stellar payouts"
              className={inputClass}
            />
          </Field>
        </FormDialog>
      )}
    </>
  );
}
