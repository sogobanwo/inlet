"use client";

import { useState } from "react";
import { useToast } from "@/components/providers/toast-provider";
import { FormDialog } from "@/components/ui/form-dialog";
import { Field, inputClass } from "@/components/ui/kit";
import { useRemoveMember, useSetRole } from "@/lib/api";
import { roleAbilities, roleNames } from "@/lib/roles";
import type { Role, TeamMember } from "@/lib/types";

function RoleField({ role, onChange }: { role: Role; onChange: (role: Role) => void }) {
  return (
    <div className="flex flex-col gap-2">
      <Field label="Role">
        <select value={role} onChange={(e) => onChange(e.target.value as Role)} className={inputClass}>
          {(Object.keys(roleNames) as Role[]).map((r) => <option key={r} value={r}>{roleNames[r]}</option>)}
        </select>
      </Field>
      <p className="text-[0.8125rem] text-muted">{roleAbilities[role]}.</p>
    </div>
  );
}

export function InviteDialog({ pending, error, onSubmit, onClose }: {
  pending: boolean;
  error: Error | null;
  onSubmit: (email: string, role: Role) => void;
  onClose: () => void;
}) {
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>("developer");
  return (
    <FormDialog
      title="Invite someone"
      sub="You'll get a link to send them. They choose their own password."
      submitLabel="Create link"
      pending={pending}
      error={error}
      onSubmit={() => onSubmit(email.trim().toLowerCase(), role)}
      onClose={onClose}
    >
      <div className="flex flex-col gap-3.5">
        <Field label="Email">
          <input type="email" required autoFocus value={email} onChange={(e) => setEmail(e.target.value)} className={inputClass} />
        </Field>
        <RoleField role={role} onChange={setRole} />
      </div>
    </FormDialog>
  );
}

export function RoleDialog({ person, onClose }: { person: TeamMember; onClose: () => void }) {
  const toast = useToast();
  const save = useSetRole();
  const [role, setRole] = useState<Role>(person.role);
  return (
    <FormDialog
      title={`Change ${person.name}'s role`}
      sub="It takes effect right away."
      submitLabel="Save role"
      pending={save.isPending}
      error={save.error}
      onClose={onClose}
      onSubmit={() =>
        save.mutate({ id: person.id, role }, {
          onSuccess: () => {
            toast("Role saved");
            onClose();
          },
        })
      }
    >
      <RoleField role={role} onChange={setRole} />
    </FormDialog>
  );
}

export function RemoveDialog({ person, onClose }: { person: TeamMember; onClose: () => void }) {
  const toast = useToast();
  const remove = useRemoveMember();
  return (
    <FormDialog
      title={`Remove ${person.name}?`}
      sub="They're signed out right away. API keys keep working, so revoke any they may have copied."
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
