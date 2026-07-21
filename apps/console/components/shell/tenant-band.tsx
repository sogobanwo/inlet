"use client";

import { useTenantScope } from "@/components/providers/tenant-provider";

/** Persistent camel band while a tenant is scoped; every scoped read is audited. */
export function TenantBand() {
  const { scoped, exitTenant } = useTenantScope();
  if (!scoped) return null;

  return (
    <div className="flex items-center gap-2.5 border-b border-accent-line bg-accent-soft px-6 py-[7px] text-[0.8125rem] text-accent-text">
      <span className="h-[7px] w-[7px] flex-none rounded-full bg-accent" />
      <span>
        Viewing tenant <b className="text-ink">{scoped.name}</b> · cross-tenant lookups are audited
      </span>
      <button
        type="button"
        onClick={exitTenant}
        className="ml-auto cursor-pointer border-none bg-transparent p-0 font-medium text-primary"
      >
        Exit tenant view
      </button>
    </div>
  );
}
