"use client";

import { useState } from "react";
import { useEnv } from "@/components/providers/env-provider";
import { Btn, Card, Field, KvRow, PageHeader, inputClass } from "@/components/ui/kit";
import { StatusPill } from "@/components/ui/status-pill";
import { Dialog } from "@/components/ui/dialog";
import { SecretOnce } from "@/components/ui/secret-once";
import { useToast } from "@/components/providers/toast-provider";
import { getData, generated } from "@/lib/data";
import type { Delivery } from "@/lib/types";
import { cn } from "@/lib/utils";

const toneClass = { ok: "text-ok", warn: "text-warn", err: "text-err" } as const;

export function WebhooksContent() {
  const { env } = useEnv();
  const toast = useToast();
  const { endpoints, deliveries } = getData(env);
  const [creating, setCreating] = useState(false);
  const [url, setUrl] = useState("");
  const [secret, setSecret] = useState<string | null>(null);
  const [openDelivery, setOpenDelivery] = useState<Delivery>(deliveries[1]);

  const createEndpoint = () => {
    setSecret(generated.signingSecret(env));
    setCreating(false);
    setUrl("");
  };

  return (
    <>
      <PageHeader
        title="Webhooks"
        sub="Signed, replay-protected event delivery. Verify every signature with the SDK."
        action={<Btn onClick={() => setCreating(true)}>+ Add endpoint</Btn>}
      />

      {secret && (
        <SecretOnce
          label="Signing secret — shown once"
          headline="Store this now. It is never shown again."
          body={
            <>
              Inlet stores only a hash of this secret. If you lose it you must roll the endpoint. Use
              it to verify the <span className="font-mono text-ink">x-inlet-signature</span> header on
              every delivery.
            </>
          }
          secret={secret}
          maskPrefixLength={11}
          confirmLabel="I've stored it"
          onDismiss={() => setSecret(null)}
        />
      )}

      <div className="text-[1.0625rem] font-semibold text-ink">Endpoints</div>
      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className="grid grid-cols-[2fr_0.7fr_0.9fr_24px] gap-3 border-b border-hair px-4 py-[11px]">
          <div className="th-label">Endpoint URL</div>
          <div className="th-label">Status</div>
          <div className="th-label">Created</div>
          <div />
        </div>
        {endpoints.map((e) => (
          <div
            key={e.id}
            className="grid grid-cols-[2fr_0.7fr_0.9fr_24px] items-center gap-3 border-b border-hair px-4 py-[13px] transition-colors last:border-b-0 hover:bg-[var(--hover)]"
          >
            <span className="truncate font-mono text-[0.8125rem] tabular-nums text-ink">{e.url}</span>
            <StatusPill status={e.status} />
            <span className="font-mono text-[0.8125rem] text-muted">{e.createdAt}</span>
            <span className="text-muted">›</span>
          </div>
        ))}
      </div>

      <div>
        <div className="text-[1.0625rem] font-semibold text-ink">Recent deliveries</div>
        <div className="mt-[3px] text-[0.8125rem] text-muted">
          Per endpoint. Failed deliveries retry with exponential backoff.
        </div>
      </div>
      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className="grid grid-cols-[1.1fr_1fr_0.6fr_0.7fr_0.9fr_80px] gap-3 border-b border-hair px-4 py-[11px]">
          <div className="th-label">Event</div>
          <div className="th-label">Transfer</div>
          <div className="th-label">Code</div>
          <div className="th-label text-right">Attempts</div>
          <div className="th-label">Next retry</div>
          <div />
        </div>
        {deliveries.map((d) => (
          <button
            key={d.id}
            type="button"
            onClick={() => setOpenDelivery(d)}
            className={cn(
              "grid w-full grid-cols-[1.1fr_1fr_0.6fr_0.7fr_0.9fr_80px] items-center gap-3 border-b border-hair px-4 py-[13px] text-left transition-colors last:border-b-0 hover:bg-[var(--hover)]",
              d.id === openDelivery.id && "bg-[var(--hover)]",
            )}
          >
            <span className="font-mono text-[0.8125rem] tabular-nums text-primary">{d.event}</span>
            <span className="font-mono text-[0.8125rem] tabular-nums text-ink">{d.transferRef}</span>
            <span
              className={cn(
                "font-mono text-[0.8125rem]",
                d.code >= 200 && d.code < 300 ? "text-ok" : "text-err",
              )}
            >
              {d.code}
            </span>
            <span className="text-right font-mono text-[0.8125rem] tabular-nums text-muted">
              {d.attempts}
            </span>
            <span className="font-mono text-[0.8125rem] text-muted">{d.nextRetry ?? "—"}</span>
            <span className="flex justify-end">
              <span
                onClick={(ev) => {
                  ev.stopPropagation();
                  toast("Redelivery queued");
                }}
                className="cursor-pointer rounded-md border border-primary-line px-2 py-[3px] text-xs text-primary"
              >
                Redeliver
              </span>
            </span>
          </button>
        ))}
      </div>

      <DeliveryDetail delivery={openDelivery} onRedeliver={() => toast("Redelivery queued")} />

      <Dialog
        open={creating}
        onClose={() => setCreating(false)}
        title="Add webhook endpoint"
        sub="We'll show the signing secret once, right after you create it."
        width={440}
      >
        <div className="mb-5">
          <Field label="Endpoint URL">
            <input
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://api.yourapp.com/webhooks/inlet"
              className={cn(inputClass, "font-mono text-sm")}
            />
          </Field>
        </div>
        <div className="flex justify-end gap-2.5">
          <Btn variant="secondary" onClick={() => setCreating(false)}>
            Cancel
          </Btn>
          <Btn onClick={createEndpoint}>Create endpoint</Btn>
        </div>
      </Dialog>
    </>
  );
}

function DeliveryDetail({
  delivery,
  onRedeliver,
}: {
  delivery: Delivery;
  onRedeliver: () => void;
}) {
  return (
    <Card className="overflow-hidden">
      <div className="border-b border-hair px-5 py-4 text-sm font-semibold text-ink">
        Delivery detail · {delivery.transferRef}
      </div>
      <div className="grid grid-cols-1 gap-6 p-5 nav:grid-cols-2">
        <div>
          <div className="th-label mb-2">Request headers</div>
          <KvRow k="x-inlet-signature">
            <span className="break-all font-mono text-[0.8125rem] tabular-nums text-ink">
              {delivery.signature}
            </span>
          </KvRow>
          <KvRow k="content-type">
            <span className="font-mono text-[0.8125rem] tabular-nums text-ink">application/json</span>
          </KvRow>
          <div className="th-label mb-2 mt-[18px]">Attempts</div>
          {delivery.attemptLog.map((a) => (
            <KvRow key={a.n} k={`attempt ${a.n}`}>
              <span className={cn("font-mono text-[0.8125rem] tabular-nums", toneClass[a.tone])}>
                {a.result}
              </span>
            </KvRow>
          ))}
        </div>
        <div>
          <div className="th-label mb-2">Payload</div>
          <div className="rounded-[10px] bg-ink p-3.5 font-mono text-xs leading-[1.8] text-bg">
            <div>{"{"} &quot;event&quot;: &quot;{delivery.payload.event}&quot;,</div>
            <div>&nbsp;&nbsp;&quot;memo&quot;: &quot;{delivery.payload.memo ?? ""}&quot;,</div>
            <div>&nbsp;&nbsp;&quot;amount_raw&quot;: &quot;{delivery.payload.amount_raw}&quot; {"}"}</div>
          </div>
          <div className="mt-3.5">
            <Btn variant="secondary" onClick={onRedeliver}>
              Redeliver now
            </Btn>
          </div>
        </div>
      </div>
    </Card>
  );
}
