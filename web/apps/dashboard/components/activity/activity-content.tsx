"use client";

import { PageHeader } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { type Column, Table } from "@/components/ui/table";
import { useActivity } from "@/lib/api";
import { formatDate, timeAgo } from "@/lib/format";
import type { ActivityEvent } from "@/lib/types";

const sentences: Record<string, (detail: string) => string> = {
  "business.created": () => "Created this business",
  "signin.new_device": () => "Signed in on a new device",
  "password.changed": () => "Changed their password",
  "team.invited": (d) => `Invited ${d}`,
  "team.invite_cancelled": (d) => `Cancelled the invite for ${d}`,
  "team.joined": (d) => `Joined the team as ${d}`,
  "team.role_changed": (d) => `Changed the role of ${d}`,
  "team.removed": (d) => `Removed ${d}`,
  "key.created": (d) => `Created the API key “${d}”`,
  "key.revoked": (d) => `Revoked the API key “${d}”`,
};

const columns: Column<ActivityEvent>[] = [
  {
    header: "Person",
    cell: (e) => (
      <>
        <span className="block text-ink">{e.actor_name}</span>
        <span className="block text-xs text-muted">{e.actor_email}</span>
      </>
    ),
  },
  { header: "What they did", cell: (e) => <span className="break-words">{sentences[e.action]?.(e.detail) ?? e.action}</span> },
  {
    header: "When",
    align: "right",
    cell: (e) => <span title={formatDate(e.created_at)} className="text-xs text-muted">{timeAgo(e.created_at)}</span>,
  },
];

export function ActivityContent() {
  const activity = useActivity();
  return (
    <>
      <PageHeader title="Activity" sub="Changes to your team, API keys and sign-ins. The latest 100, newest first." />
      <QueryState query={activity} empty={{ title: "Nothing yet", body: "Changes your team makes show up here." }}>
        {(rows) => <Table columns={columns} rows={rows} />}
      </QueryState>
    </>
  );
}
