"use client";

import { useState } from "react";
import { PageHeader } from "@/components/ui/kit";
import { Pager } from "@/components/ui/pager";
import { QueryState } from "@/components/ui/query-state";
import { type Column, Table } from "@/components/ui/table";
import { useAudit } from "@/lib/api";
import { formatDate } from "@/lib/format";
import type { AuditEntry } from "@/lib/types";

const actions: Record<string, string> = {
  "api_key.create": "Created an API key",
  "api_key.deactivate": "Revoked an API key",
  "asset.auto_provision": "Found a token nobody has reviewed",
  "asset.approve": "Approved a token",
  "asset.withdraw_approval": "Withdrew approval of a token",
  "chain.halt": "Stopped reading payments",
  "chain.resume": "Started reading payments again",
  "customer.create": "Added a customer",
  "monitored_account.create": "Added a deposit address",
  "monitored_account.deactivate": "Stopped watching an address",
  "reconciliation_case.assign": "Assigned an unmatched deposit",
  "reconciliation_case.open": "Opened an unmatched deposit",
  "reconciliation_case.resolve_by_routing": "Credited an unmatched deposit",
  "reconciliation_case.write_off": "Wrote off a deposit",
  "staff.bootstrap": "Created a staff account from the command line",
  "staff.create": "Added a team member",
  "staff.deactivate": "Removed a team member",
  "user.kyc_update": "Changed an identity check",
};

const columns: Column<AuditEntry>[] = [
  { header: "When", cell: (e) => <span className="text-muted">{formatDate(e.created_at)}</span> },
  { header: "Who", cell: (e) => <span className="text-ink">{e.admin_email}</span> },
  { header: "What", cell: (e) => <span className="text-ink">{actions[e.action] ?? e.action}</span> },
  {
    header: "Details",
    cell: (e) => (
      <details>
        <summary className="cursor-pointer text-primary">Show</summary>
        <pre className="mt-2 max-w-[34rem] overflow-x-auto font-mono text-xs text-muted">
          {JSON.stringify({ [e.entity_type ?? "id"]: e.entity_id, ...(e.detail as object) }, null, 2)}
        </pre>
      </details>
    ),
  },
];

export function AuditScreen() {
  const [page, setPage] = useState(0);
  const audit = useAudit(page);
  return (
    <>
      <PageHeader title="Audit log" sub="Every change staff make. Nobody can edit or delete it." />
      <QueryState query={audit} empty={{ title: "Nothing yet", body: "Changes will be listed here." }}>
        {(rows) => <Table columns={columns} rows={rows} />}
      </QueryState>
      <Pager page={page} count={audit.data?.length ?? 0} onPage={setPage} />
    </>
  );
}
