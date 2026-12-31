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
import {
  useCreateEndpoint,
  useDeactivateEndpoint,
  useWebhookEndpoints,
  useWebhookEvents,
} from "@/lib/api";
import { formatDate, timeAgo } from "@/lib/format";
import type { WebhookEndpoint, WebhookEvent } from "@/lib/types";

const eventColumns: Column<WebhookEvent>[] = [
  { header: "Event", cell: (e) => <Mono>{e.event_type}</Mono> },
  {
    header: "Delivery",
    cell: (e) => (
      <span>
        <StatusPill status={e.status} />
        {e.failure_reason && (
          <span className="block max-w-[320px] truncate text-xs text-muted" title={e.failure_reason}>
            {e.failure_reason}
          </span>
        )}
      </span>
    ),
  },
  {
    header: "Endpoint",
    cell: (e) => <Mono className="block max-w-[320px] truncate text-muted">{e.endpoint_url}</Mono>,
  },
  { header: "Failed attempts", align: "right", cell: (e) => <Mono>{e.retry_count}</Mono> },
  {
    header: "Created",
    align: "right",
    cell: (e) => <span className="text-xs text-muted">{timeAgo(e.created_at)}</span>,
  },
];

export function WebhooksContent() {
  const { readOnly } = useEnv();
  const toast = useToast();
  const endpoints = useWebhookEndpoints();
  const events = useWebhookEvents();
  const create = useCreateEndpoint();
  const deactivate = useDeactivateEndpoint();
  const [creating, setCreating] = useState(false);
  const [url, setUrl] = useState("");
  const [stopping, setStopping] = useState<WebhookEndpoint | null>(null);

  const endpointColumns: Column<WebhookEndpoint>[] = [
    { header: "URL", cell: (e) => <Mono>{e.url}</Mono> },
    { header: "Status", cell: (e) => <StatusPill status={e.active ? "active" : "inactive"} /> },
    {
      header: "Created",
      align: "right",
      cell: (e) => <span className="text-xs text-muted">{formatDate(e.created_at)}</span>,
    },
    {
      header: "Action",
      align: "right",
      cell: (e) =>
        e.active && !readOnly ? (
          <button
            type="button"
            onClick={() => {
              deactivate.reset();
              setStopping(e);
            }}
            className="cursor-pointer text-[0.8125rem] text-err hover:underline"
          >
            Deactivate
          </button>
        ) : null,
    },
  ];

  const open = () => {
    create.reset();
    setUrl("");
    setCreating(true);
  };
  const button = readOnly ? undefined : <Btn onClick={open}>Add endpoint</Btn>;

  return (
    <>
      <PageHeader
        title="Webhooks"
        sub="Inlet sends a signed message to your server when a deposit is confirmed and when its proof is published."
        action={button}
      />

      {create.data && !creating && (
        <SecretOnce
          label="Signing secret"
          headline="Copy this now. It won't be shown again."
          body="Your server uses it to check that a message really came from Inlet."
          secret={create.data.signing_secret}
          maskPrefixLength={6}
          confirmLabel="I've stored it"
          onDismiss={() => create.reset()}
        />
      )}

      <QueryState
        query={endpoints}
        empty={{ title: "No endpoints yet", body: "Add the HTTPS address Inlet should notify.", action: button }}
      >
        {(rows) => <Table columns={endpointColumns} rows={rows} />}
      </QueryState>

      <PageHeader title="Recent events" sub="The latest 50. Failed deliveries are retried." />
      <QueryState
        query={events}
        empty={{ title: "No events yet", body: "They appear when a deposit is confirmed." }}
      >
        {(rows) => <Table columns={eventColumns} rows={rows} />}
      </QueryState>

      {creating && (
        <FormDialog
          title="Add webhook endpoint"
          sub="You'll see its signing secret once, right after this."
          submitLabel="Add endpoint"
          pending={create.isPending}
          error={create.error}
          onSubmit={() => create.mutate(url.trim(), { onSuccess: () => setCreating(false) })}
          onClose={() => setCreating(false)}
        >
          <Field label="Endpoint URL">
            <input
              type="url"
              required
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://api.example.com/webhooks/inlet"
              className={inputClass}
            />
          </Field>
        </FormDialog>
      )}

      {stopping && (
        <FormDialog
          title="Deactivate this endpoint?"
          sub={`Inlet will stop notifying ${stopping.url}. This can't be undone.`}
          submitLabel="Deactivate"
          pending={deactivate.isPending}
          error={deactivate.error}
          onSubmit={() =>
            deactivate.mutate(stopping.id, {
              onSuccess: () => {
                setStopping(null);
                toast("Endpoint deactivated");
              },
            })
          }
          onClose={() => setStopping(null)}
        />
      )}
    </>
  );
}
