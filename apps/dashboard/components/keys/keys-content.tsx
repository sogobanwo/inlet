"use client";

import { useState } from "react";
import { useEnv } from "@/components/providers/env-provider";
import { Btn, Field, PageHeader, inputClass } from "@/components/ui/kit";
import { Dialog } from "@/components/ui/dialog";
import { SecretOnce } from "@/components/ui/secret-once";
import { useToast } from "@/components/providers/toast-provider";
import { getData, generated } from "@/lib/data";

export function KeysContent() {
  const { env } = useEnv();
  const toast = useToast();
  const { apiKeys } = getData(env);
  const [creating, setCreating] = useState(false);
  const [name, setName] = useState("");
  const [newKey, setNewKey] = useState<string | null>(null);

  const createKey = () => {
    setNewKey(generated.apiKey(env));
    setCreating(false);
    setName("");
  };

  return (
    <>
      <PageHeader
        title="API keys"
        sub="Authenticate the SDK and REST API. Inlet stores only a SHA-256 hash of each key."
        action={<Btn onClick={() => setCreating(true)}>+ Create key</Btn>}
      />

      {newKey && (
        <SecretOnce
          label="New key — shown once"
          headline="Copy this key now. It is never shown again."
          body="Only the SHA-256 hash is stored, so a database leak never exposes a usable credential. If you lose this key, revoke it and create a new one."
          secret={newKey}
          maskPrefixLength={17}
          confirmLabel="I've copied it"
          onDismiss={() => setNewKey(null)}
        />
      )}

      <div className="overflow-hidden rounded-xl border border-hair bg-surface">
        <div className="grid grid-cols-[1.2fr_1.4fr_0.9fr_0.9fr_80px] gap-3 border-b border-hair px-4 py-[11px]">
          <div className="th-label">Name</div>
          <div className="th-label">Prefix</div>
          <div className="th-label">Created</div>
          <div className="th-label">Last used</div>
          <div />
        </div>
        {apiKeys.map((k) => (
          <div
            key={k.id}
            className="grid grid-cols-[1.2fr_1.4fr_0.9fr_0.9fr_80px] items-center gap-3 border-b border-hair px-4 py-[13px] transition-colors last:border-b-0 hover:bg-[var(--hover)]"
          >
            <span className="font-medium text-ink">{k.name}</span>
            <span className="font-mono text-[0.8125rem] tabular-nums text-muted">{k.prefix}</span>
            <span className="font-mono text-[0.8125rem] text-muted">{k.createdAt}</span>
            <span className="font-mono text-[0.8125rem] text-muted">{k.lastUsed}</span>
            <span className="flex justify-end">
              <button
                type="button"
                onClick={() => toast("Key revoked")}
                className="cursor-pointer rounded-md border border-err px-[9px] py-[3px] text-xs text-err transition-[filter] hover:brightness-105"
              >
                Revoke
              </button>
            </span>
          </div>
        ))}
      </div>
      <div className="text-[0.8125rem] text-muted">
        Sandbox keys are prefixed <span className="font-mono text-ink">inlet_sandbox_</span> and live
        keys <span className="font-mono text-ink">inlet_live_</span>. Revoking a key takes effect
        immediately.
      </div>

      <Dialog
        open={creating}
        onClose={() => setCreating(false)}
        title="Create API key"
        sub="Name it so you know where it runs. The key is shown once after creation."
      >
        <div className="mb-5">
          <Field label="Name">
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g. Production server"
              className={inputClass}
            />
          </Field>
        </div>
        <div className="flex justify-end gap-2.5">
          <Btn variant="secondary" onClick={() => setCreating(false)}>
            Cancel
          </Btn>
          <Btn onClick={createKey}>Create key</Btn>
        </div>
      </Dialog>
    </>
  );
}
