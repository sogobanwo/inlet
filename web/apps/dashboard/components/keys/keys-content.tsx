"use client";

import { useState } from "react";
import { useEnv } from "@/components/providers/env-provider";
import { useToast } from "@/components/providers/toast-provider";
import { FormDialog } from "@/components/ui/form-dialog";
import { Btn, Field, PageHeader, inputClass } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { SecretOnce } from "@/components/ui/secret-once";
import { StatusPill } from "@/components/ui/status-pill";
import { type Column, Mono, Table } from "@/components/ui/table";
import { useApiKeys, useCreateApiKey, useRevokeApiKey } from "@/lib/api";
import { formatDate } from "@/lib/format";
import type { ApiKey } from "@/lib/types";

const prefix = (k: ApiKey) => (k.environment === "sandbox" ? "inlet_sandbox_" : "inlet_live_");

export function KeysContent() {
  const { readOnly } = useEnv();
  const toast = useToast();
  const keys = useApiKeys();
  const create = useCreateApiKey();
  const revoke = useRevokeApiKey();
  const [creating, setCreating] = useState(false);
  const [name, setName] = useState("");
  const [revoking, setRevoking] = useState<ApiKey | null>(null);

  const columns: Column<ApiKey>[] = [
    { header: "Name", cell: (k) => <span className="text-ink">{k.name ?? "Made by Inlet"}</span> },
    { header: "Key", cell: (k) => <Mono className="text-muted">{prefix(k)}…{k.hint}</Mono> },
    { header: "Status", cell: (k) => <StatusPill status={k.active ? "active" : "revoked"} /> },
    { header: "Created by", cell: (k) => <span className="text-muted">{k.created_by ?? "—"}</span> },
    {
      header: "Created",
      align: "right",
      cell: (k) => <span className="text-xs text-muted">{formatDate(k.created_at)}</span>,
    },
    {
      header: "Action",
      align: "right",
      cell: (k) =>
        k.active && !readOnly ? (
          <button
            type="button"
            onClick={() => {
              revoke.reset();
              setRevoking(k);
            }}
            className="cursor-pointer text-[0.8125rem] text-err hover:underline"
          >
            Revoke
          </button>
        ) : null,
    },
  ];

  const open = () => {
    create.reset();
    setName("");
    setCreating(true);
  };
  const button = readOnly ? undefined : <Btn onClick={open}>Create key</Btn>;

  return (
    <>
      <PageHeader
        title="API keys"
        sub="Your server uses a key to connect to Inlet. These keys work on the Stellar test network."
        action={button}
      />

      {create.data && !creating && (
        <SecretOnce
          label="API key"
          headline="Copy this now. It won't be shown again."
          body="Keep it on your server, never in a web page or an app. Inlet only stores a fingerprint of it."
          secret={create.data.key}
          maskPrefixLength={14}
          confirmLabel="I've stored it"
          onDismiss={() => create.reset()}
        />
      )}

      <QueryState
        query={keys}
        empty={{ title: "No API keys yet", body: "Create one to connect your server to Inlet.", action: button }}
      >
        {(rows) => <Table columns={columns} rows={rows} />}
      </QueryState>

      {creating && (
        <FormDialog
          title="Create an API key"
          sub="You'll see it once, right after this."
          submitLabel="Create key"
          pending={create.isPending}
          error={create.error}
          onSubmit={() => create.mutate(name, { onSuccess: () => setCreating(false) })}
          onClose={() => setCreating(false)}
        >
          <Field label="What is it for?">
            <input
              required
              autoFocus
              maxLength={100}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Checkout server"
              className={inputClass}
            />
          </Field>
        </FormDialog>
      )}

      {revoking && (
        <FormDialog
          title={`Revoke ${revoking.name ?? "this key"}?`}
          sub="Anything still using it stops working right away. This can't be undone."
          submitLabel="Revoke key"
          pending={revoke.isPending}
          error={revoke.error}
          onSubmit={() =>
            revoke.mutate(revoking.id, {
              onSuccess: () => {
                setRevoking(null);
                toast("Key revoked");
              },
            })
          }
          onClose={() => setRevoking(null)}
        />
      )}
    </>
  );
}
