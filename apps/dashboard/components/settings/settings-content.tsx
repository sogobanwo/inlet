"use client";

import { useState, useSyncExternalStore } from "react";
import { useTheme } from "next-themes";
import { Btn, Card, Field, PageHeader, inputClass } from "@/components/ui/kit";
import { Dialog } from "@/components/ui/dialog";
import { useToast } from "@/components/providers/toast-provider";
import { members } from "@/lib/data";
import { cn } from "@/lib/utils";

const tabs = ["Profile", "Organization", "Appearance"] as const;
type Tab = (typeof tabs)[number];

const noopSubscribe = () => () => {};

export function SettingsContent() {
  const toast = useToast();
  const { theme, setTheme } = useTheme();
  const mounted = useSyncExternalStore(noopSubscribe, () => true, () => false);
  const [tab, setTab] = useState<Tab>("Profile");
  const [confirmClose, setConfirmClose] = useState(false);

  return (
    <>
      <PageHeader title="Settings" />

      <div className="flex border-b border-hair">
        {tabs.map((t) => (
          <button
            key={t}
            type="button"
            onClick={() => setTab(t)}
            className={cn(
              "mr-5 cursor-pointer border-none border-b-2 bg-transparent px-1 py-2.5 text-sm",
              tab === t
                ? "border-primary font-semibold text-ink"
                : "border-transparent font-medium text-muted",
            )}
          >
            {t}
          </button>
        ))}
      </div>

      {tab === "Profile" && (
        <Card className="max-w-[520px] p-[22px]">
          <div className="mb-4 text-[0.9375rem] font-semibold text-ink">Profile</div>
          <div className="flex flex-col gap-3.5">
            <Field label="Full name">
              <input defaultValue="Ava Chen" className={inputClass} />
            </Field>
            <Field label="Email">
              <input type="email" defaultValue="ava@acme.com" className={inputClass} />
            </Field>
            <div className="flex gap-2.5">
              <Btn onClick={() => toast("Profile saved")}>Save changes</Btn>
              <Btn variant="secondary">Change password</Btn>
            </div>
          </div>
        </Card>
      )}

      {tab === "Appearance" && (
        <Card className="max-w-[520px] p-[22px]">
          <div className="mb-4 text-[0.9375rem] font-semibold text-ink">Appearance</div>
          <div className="mb-3.5 text-[0.8125rem] text-muted">
            Choose how the dashboard looks. Both themes are first-class.
          </div>
          <button
            type="button"
            onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
            className="flex cursor-pointer items-center gap-2.5 rounded-[10px] border border-line bg-bg px-3.5 py-[11px] text-sm text-ink"
          >
            <span>{mounted && theme === "dark" ? "☀" : "☾"}</span>
            Toggle theme
          </button>
        </Card>
      )}

      {tab === "Organization" && (
        <>
          <Card className="p-[22px]">
            <div className="mb-4 text-[0.9375rem] font-semibold text-ink">Organization</div>
            <div className="mb-2 max-w-[520px]">
              <Field label="Organization name">
                <input defaultValue="Acme Payments" className={inputClass} />
              </Field>
            </div>
            <div className="th-label mb-1 mt-4">Members</div>
            {members.map((m) => (
              <div
                key={m.email}
                className="flex items-center gap-3 border-b border-hair py-3 last:border-b-0"
              >
                <span className="flex h-[30px] w-[30px] flex-none items-center justify-center rounded-full bg-primary-soft text-xs font-semibold text-primary">
                  {m.name[0]}
                </span>
                <div className="min-w-0 flex-1">
                  <div className="text-sm font-medium text-ink">{m.name}</div>
                  <div className="font-mono text-xs text-muted">{m.email}</div>
                </div>
                <span className="rounded-md border border-hair px-[9px] py-[3px] text-xs text-muted">
                  {m.role}
                </span>
              </div>
            ))}
            <div className="mt-4">
              <Btn variant="secondary">+ Invite member</Btn>
            </div>
          </Card>

          <div className="flex flex-wrap items-center justify-between gap-4 rounded-[14px] border border-err bg-err-soft p-[22px]">
            <div>
              <div className="mb-1 text-[0.9375rem] font-semibold text-err">Danger zone</div>
              <div className="text-[0.8125rem] text-muted">
                Close this organization. This cannot be undone and requires confirmation.
              </div>
            </div>
            <Btn variant="danger" onClick={() => setConfirmClose(true)}>
              Close organization
            </Btn>
          </div>
        </>
      )}

      <Dialog
        open={confirmClose}
        onClose={() => setConfirmClose(false)}
        title="Close organization?"
        sub="This permanently closes Acme Payments and revokes all keys. This cannot be undone."
      >
        <div className="flex justify-end gap-2.5">
          <Btn variant="secondary" onClick={() => setConfirmClose(false)}>
            Cancel
          </Btn>
          <Btn variant="danger" onClick={() => setConfirmClose(false)}>
            Close organization
          </Btn>
        </div>
      </Dialog>
    </>
  );
}
