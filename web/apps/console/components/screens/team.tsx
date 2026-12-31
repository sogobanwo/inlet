"use client";

import { useState } from "react";
import { useMember } from "@/components/providers/member-provider";
import { useToast } from "@/components/providers/toast-provider";
import { FormDialog } from "@/components/ui/form-dialog";
import { Btn, Field, PageHeader, inputClass } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { SecretOnce } from "@/components/ui/secret-once";
import { StatusPill } from "@/components/ui/status-pill";
import { type Column, Table } from "@/components/ui/table";
import { useAddMember, useRemoveMember, useTeam } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import { roleAbilities, roleNames } from "@/lib/roles";
import type { Member, Role } from "@/lib/types";

export function TeamScreen() {
  const me = useMember();
  const team = useTeam();
  const [adding, setAdding] = useState(false);
  const [password, setPassword] = useState("");
  const [removing, setRemoving] = useState<Member | null>(null);

  const columns: Column<Member>[] = [
    {
      header: "Person",
      cell: (m) => (
        <>
          <span className="block text-ink">{m.display_name || m.email}{m.id === me.id && " (you)"}</span>
          {m.display_name && <span className="block text-xs text-muted">{m.email}</span>}
        </>
      ),
    },
    { header: "Role", cell: (m) => <span title={roleAbilities[m.role]}>{roleNames[m.role]}</span> },
    { header: "Status", cell: (m) => <StatusPill status={m.active ? "active" : "removed"} /> },
    { header: "Last sign-in", align: "right", cell: (m) => <span className="text-xs text-muted">{m.last_login_at ? timeAgo(m.last_login_at) : "Never"}</span> },
    {
      header: "Action",
      align: "right",
      cell: (m) => me.canManageTeam && m.active && m.id !== me.id && (
        <Btn variant="danger" className="px-3 py-1.5 text-[0.8125rem]" onClick={() => setRemoving(m)}>Remove</Btn>
      ),
    },
  ];

  return (
    <>
      <PageHeader
        title="Team"
        sub="People who can sign in here."
        action={me.canManageTeam && <Btn onClick={() => setAdding(true)}>Add person</Btn>}
      />
      {password && (
        <SecretOnce
          label="Shown once"
          headline="Copy their password now"
          body="Inlet doesn't keep a copy. Send it to them in a private way."
          secret={password}
          maskPrefixLength={0}
          confirmLabel="I've copied it"
          onDismiss={() => setPassword("")}
        />
      )}
      <QueryState query={team} empty={{ title: "Nobody yet", body: "Add the first person." }}>
        {(rows) => <Table columns={columns} rows={rows} />}
      </QueryState>
      {adding && <AddPerson onPassword={setPassword} onClose={() => setAdding(false)} />}
      {removing && <RemovePerson person={removing} onClose={() => setRemoving(null)} />}
    </>
  );
}

function AddPerson({ onPassword, onClose }: { onPassword: (password: string) => void; onClose: () => void }) {
  const add = useAddMember();
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [role, setRole] = useState<Role>("ops");
  return (
    <FormDialog
      title="Add a person"
      sub="Inlet makes a password for them to sign in with."
      submitLabel="Add person"
      pending={add.isPending}
      error={add.error}
      onClose={onClose}
      onSubmit={() =>
        // Lower case, because that is how sign-in looks it up.
        add.mutate({ email: email.trim().toLowerCase(), display_name: name.trim(), role }, {
          onSuccess: (res) => {
            onPassword(res.password);
            onClose();
          },
        })
      }
    >
      <div className="flex flex-col gap-3.5">
        <Field label="Email">
          <input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} className={inputClass} />
        </Field>
        <Field label="Name (optional)">
          <input value={name} onChange={(e) => setName(e.target.value)} className={inputClass} />
        </Field>
        <Field label="Role">
          <select value={role} onChange={(e) => setRole(e.target.value as Role)} className={inputClass}>
            {(Object.keys(roleNames) as Role[]).map((r) => <option key={r} value={r}>{roleNames[r]}</option>)}
          </select>
        </Field>
        <p className="text-[0.8125rem] text-muted">{roleAbilities[role]}.</p>
      </div>
    </FormDialog>
  );
}

function RemovePerson({ person, onClose }: { person: Member; onClose: () => void }) {
  const toast = useToast();
  const remove = useRemoveMember();
  return (
    <FormDialog
      title={`Remove ${person.display_name || person.email}?`}
      sub="They're signed out right away and can't sign in again. What they did stays in the audit log."
      submitLabel="Remove"
      pending={remove.isPending}
      error={remove.error}
      onClose={onClose}
      onSubmit={() =>
        remove.mutate(person.id, {
          onSuccess: () => {
            toast("Person removed");
            onClose();
          },
        })
      }
    />
  );
}
