"use client";

import { useState } from "react";
import { useEnv } from "@/components/providers/env-provider";
import { useToast } from "@/components/providers/toast-provider";
import { CopyButton } from "@/components/ui/copy-button";
import { Btn, PageHeader, SkeletonRows, StateCard } from "@/components/ui/kit";
import { type Column, Table } from "@/components/ui/table";
import { useCancelInvite, useInvite, useTeam } from "@/lib/api";
import { formatDate, timeAgo } from "@/lib/format";
import { roleAbilities, roleNames } from "@/lib/roles";
import type { Invite, Role, TeamMember } from "@/lib/types";
import { InviteDialog, RemoveDialog, RoleDialog } from "./team-dialogs";

const actionClass = "cursor-pointer text-[0.8125rem] hover:underline";

export function TeamContent() {
  const { me } = useEnv();
  const toast = useToast();
  const team = useTeam();
  const invite = useInvite();
  const cancel = useCancelInvite();
  const isOwner = me?.role === "owner";
  const [inviting, setInviting] = useState(false);
  const [changing, setChanging] = useState<TeamMember | null>(null);
  const [removing, setRemoving] = useState<TeamMember | null>(null);
  const [link, setLink] = useState<{ email: string; url: string; expiresAt: string } | null>(null);

  const makeLink = (email: string, role: Role, done?: () => void) =>
    invite.mutate(
      { email, role },
      {
        onSuccess: (res) => {
          setLink({ email, url: `${window.location.origin}/join#${res.token}`, expiresAt: res.expires_at });
          done?.();
        },
      },
    );

  const members: Column<TeamMember>[] = [
    {
      header: "Person",
      cell: (m) => (
        <>
          <span className="block text-ink">{m.name}{m.id === me?.id && " (you)"}</span>
          <span className="block text-xs text-muted">{m.email}</span>
        </>
      ),
    },
    { header: "Role", cell: (m) => <span title={roleAbilities[m.role]}>{roleNames[m.role]}</span> },
    {
      header: "Last sign-in",
      cell: (m) => <span className="text-xs text-muted">{m.last_login_at ? timeAgo(m.last_login_at) : "Never"}</span>,
    },
  ];
  const invites: Column<Invite>[] = [
    { header: "Email", cell: (i) => <span className="text-ink">{i.email}</span> },
    { header: "Role", cell: (i) => roleNames[i.role] },
    { header: "Link works until", cell: (i) => <span className="text-xs text-muted">{formatDate(i.expires_at)}</span> },
  ];
  if (isOwner) {
    members.push({
      header: "Actions",
      align: "right",
      cell: (m) =>
        m.id !== me.id && (
          <span className="inline-flex gap-4">
            <button type="button" className={`${actionClass} text-primary`} onClick={() => setChanging(m)}>Change role</button>
            <button type="button" disabled={invite.isPending} className={`${actionClass} text-primary`} onClick={() => makeLink(m.email, m.role)}>
              New password link
            </button>
            <button type="button" className={`${actionClass} text-err`} onClick={() => setRemoving(m)}>Remove</button>
          </span>
        ),
    });
    invites.push({
      header: "Actions",
      align: "right",
      cell: (i) => (
        <span className="inline-flex gap-4">
          <button type="button" disabled={invite.isPending} className={`${actionClass} text-primary`} onClick={() => makeLink(i.email, i.role)}>New link</button>
          <button
            type="button"
            disabled={cancel.isPending}
            className={`${actionClass} text-err`}
            onClick={() => {
              if (link?.email === i.email) setLink(null);
              cancel.mutate(i.id, { onSuccess: () => toast("Link cancelled") });
            }}
          >
            Cancel
          </button>
        </span>
      ),
    });
  }

  const problem = (!inviting && invite.error) || cancel.error;

  return (
    <>
      <PageHeader
        title="Team"
        sub={isOwner ? "People who can open this dashboard." : "People who can open this dashboard. Owners can change this."}
        action={
          isOwner && (
            <Btn
              onClick={() => {
                invite.reset();
                setInviting(true);
              }}
            >
              Invite someone
            </Btn>
          )
        }
      />

      {link && (
        <div role="status" className="rounded-[14px] border border-accent-line bg-accent-soft p-[22px]">
          <div className="mb-1.5 text-[0.9375rem] font-semibold break-words text-ink">Send this link to {link.email}</div>
          <p className="mb-4 max-w-[52em] text-[0.8125rem] leading-normal text-muted">
            Inlet doesn&apos;t email it for you. It works once, until {formatDate(link.expiresAt)}, and lets
            whoever opens it in, so send it privately. It won&apos;t be shown again.
          </p>
          <div className="flex flex-wrap items-center gap-2.5">
            <div className="flex min-w-0 flex-1 basis-[280px] items-center gap-2.5 rounded-[10px] border border-line bg-bg px-3.5 py-3">
              <span className="min-w-0 flex-1 break-all font-mono text-[0.8125rem] text-ink">{link.url}</span>
              <CopyButton value={link.url} />
            </div>
            <Btn onClick={() => setLink(null)}>Done</Btn>
          </div>
        </div>
      )}
      {problem && <p role="alert" className="text-[0.8125rem] text-err">{problem.message}</p>}

      {team.isPending && <SkeletonRows />}
      {team.isError && !team.data && (
        <StateCard
          title="Couldn't load this"
          body={team.error.message}
          action={<Btn variant="secondary" onClick={() => team.refetch()}>Try again</Btn>}
        />
      )}
      {team.data && <Table columns={members} rows={team.data.members} />}
      {!!team.data?.invites.length && (
        <>
          <PageHeader title="Open links" sub="Invited, or sent a new password link, but not used yet." />
          <Table columns={invites} rows={team.data.invites} />
        </>
      )}

      {inviting && (
        <InviteDialog
          pending={invite.isPending}
          error={invite.error}
          onSubmit={(email, role) => makeLink(email, role, () => setInviting(false))}
          onClose={() => {
            invite.reset();
            setInviting(false);
          }}
        />
      )}
      {changing && <RoleDialog person={changing} onClose={() => setChanging(null)} />}
      {removing && <RemoveDialog person={removing} onClose={() => setRemoving(null)} />}
    </>
  );
}
