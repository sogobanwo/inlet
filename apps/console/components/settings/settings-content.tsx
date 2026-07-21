"use client";

import { useState, useSyncExternalStore } from "react";
import { useTheme } from "next-themes";
import { Card, PageHeader } from "@/components/ui/kit";
import { currentOperator, operators } from "@/lib/data";
import { cn } from "@/lib/utils";

const tabs = ["Profile", "Notifications", "Roles"] as const;
type Tab = (typeof tabs)[number];

const noopSubscribe = () => () => {};

const thresholds = [
  { label: "Ingestion lag exceeds threshold", on: true },
  { label: "Reconciliation critical item added", on: true },
  { label: "Webhook success rate drops below 95%", on: true },
  { label: "Tenant suspended", on: false },
];

export function SettingsContent() {
  const { theme, setTheme } = useTheme();
  const mounted = useSyncExternalStore(noopSubscribe, () => true, () => false);
  const [tab, setTab] = useState<Tab>("Profile");
  const [toggles, setToggles] = useState(thresholds.map((t) => t.on));

  const isAdmin = currentOperator.role === "admin";

  const profileFields = [
    { label: "Name", value: currentOperator.name },
    { label: "Email", value: currentOperator.email },
    { label: "Role", value: currentOperator.role },
  ];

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
        <div className="grid grid-cols-1 gap-4 nav:grid-cols-2">
          <Card className="p-[22px]">
            <div className="mb-4 text-[0.9375rem] font-semibold text-ink">Staff profile</div>
            <div className="flex flex-col gap-3.5">
              {profileFields.map((f) => (
                <div key={f.label} className="flex flex-col gap-1.5">
                  <span className="field-label">{f.label}</span>
                  <div className="flex items-center justify-between rounded-[10px] border border-hair bg-bg px-[13px] py-[11px] text-[0.9375rem] capitalize text-ink">
                    {f.value}
                    <span className="text-[0.6875rem] normal-case text-muted">from SSO</span>
                  </div>
                </div>
              ))}
            </div>
            <div className="mt-3.5 text-xs leading-normal text-muted">
              Profile is managed by your identity provider. Contact an admin to change your role.
            </div>
          </Card>
          <Card className="p-[22px]">
            <div className="mb-4 text-[0.9375rem] font-semibold text-ink">Appearance</div>
            <div className="mb-3.5 text-[0.8125rem] text-muted">
              The console defaults to dark. Both themes are supported.
            </div>
            <button
              type="button"
              onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
              className="flex cursor-pointer items-center gap-2.5 rounded-[10px] border border-line bg-bg px-3.5 py-[11px] text-sm text-ink"
            >
              <span>{mounted && theme === "light" ? "☾" : "☀"}</span>
              Toggle theme
            </button>
          </Card>
        </div>
      )}

      {tab === "Notifications" && (
        <Card className="p-[22px]">
          <div className="mb-4 text-[0.9375rem] font-semibold text-ink">Notification thresholds</div>
          <div className="mb-2 text-[0.8125rem] text-muted">Which anomalies page you.</div>
          {thresholds.map((t, i) => (
            <div
              key={t.label}
              className="flex items-center justify-between gap-3 border-b border-hair py-[11px] last:border-b-0"
            >
              <span className="text-sm text-ink">{t.label}</span>
              <button
                type="button"
                role="switch"
                aria-checked={toggles[i]}
                onClick={() => setToggles((prev) => prev.map((v, j) => (j === i ? !v : v)))}
                className={cn(
                  "relative h-[22px] w-[38px] cursor-pointer rounded-full transition-colors",
                  toggles[i] ? "bg-primary" : "bg-hair",
                )}
              >
                <span
                  className={cn(
                    "absolute top-0.5 h-[18px] w-[18px] rounded-full bg-white transition-[left]",
                    toggles[i] ? "left-[18px]" : "left-0.5",
                  )}
                />
              </button>
            </div>
          ))}
        </Card>
      )}

      {tab === "Roles" && (
        <Card className="p-[22px]">
          <div className="mb-4 flex items-center gap-1.5 text-[0.9375rem] font-semibold text-ink">
            Roles &amp; permissions
            <span className="rounded-[5px] border border-accent-line bg-accent-soft px-[7px] py-0.5 text-[0.6875rem] font-medium text-accent-text">
              Admin only
            </span>
          </div>
          {!isAdmin && (
            <div className="mb-4 rounded-[10px] border border-hair bg-bg px-3.5 py-3 text-[0.8125rem] text-muted">
              Your role (<span className="capitalize">{currentOperator.role}</span>) is read-only
              here. Only admins can change roles.
            </div>
          )}
          {operators.map((op) => (
            <div
              key={op.email}
              className="flex items-center gap-3 border-b border-hair py-3 last:border-b-0"
            >
              <span className="flex h-[30px] w-[30px] flex-none items-center justify-center rounded-full bg-accent-soft text-xs font-semibold text-accent-text">
                {op.name[0]}
              </span>
              <div className="min-w-0 flex-1">
                <div className="text-sm font-medium text-ink">{op.name}</div>
                <div className="font-mono text-xs text-muted">{op.email}</div>
              </div>
              <span className="rounded-md border border-hair px-[9px] py-[3px] text-xs capitalize text-muted">
                {op.role}
              </span>
            </div>
          ))}
        </Card>
      )}
    </>
  );
}
