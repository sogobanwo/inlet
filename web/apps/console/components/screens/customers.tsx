"use client";

import { useState } from "react";
import { useMember } from "@/components/providers/member-provider";
import { useToast } from "@/components/providers/toast-provider";
import { Drawer } from "@/components/ui/drawer";
import { FormDialog } from "@/components/ui/form-dialog";
import { Btn, Field, KvRow, PageHeader, inputClass } from "@/components/ui/kit";
import { Pager } from "@/components/ui/pager";
import { QueryState } from "@/components/ui/query-state";
import { SecretOnce } from "@/components/ui/secret-once";
import { StatusPill } from "@/components/ui/status-pill";
import { type Column, Mono, Table } from "@/components/ui/table";
import { useApiKeys, useCreateCustomer, useCreateKey, useCreateOwnerLink, useCustomers, useRevokeKey, useSetKyc } from "@/lib/api";
import { formatDate, middleTruncate } from "@/lib/format";
import type { ApiKey, Customer, KycStatus } from "@/lib/types";

const columns: Column<Customer>[] = [
  {
    header: "Customer",
    cell: (c) => (
      <button type="button" className="cursor-pointer text-left">
        <span className="block text-primary hover:underline">{c.org_name || c.email}</span>
        {c.org_name && <span className="block text-xs text-muted">{c.email}</span>}
      </button>
    ),
  },
  { header: "Identity check", cell: (c) => <StatusPill status={c.kyc_status} /> },
  { header: "Joined", align: "right", cell: (c) => <span className="text-xs text-muted">{formatDate(c.created_at)}</span> },
];

export function CustomersScreen() {
  const { canOperate } = useMember();
  const [page, setPage] = useState(0);
  const [adding, setAdding] = useState(false);
  const [selectedId, setSelectedId] = useState("");
  const customers = useCustomers(page);
  // From the list, so the drawer shows changes as they are saved.
  const selected = customers.data?.find((c) => c.id === selectedId);
  return (
    <>
      <PageHeader
        title="Customers"
        sub="Businesses that use Inlet. They can sign up themselves, or you can add one."
        action={canOperate && <Btn onClick={() => setAdding(true)}>Add customer</Btn>}
      />
      <QueryState query={customers} empty={{ title: "No customers yet", body: "Add one, then give them an API key." }}>
        {(rows) => <Table columns={columns} rows={rows} onRowClick={(c) => setSelectedId(c.id)} />}
      </QueryState>
      <Pager page={page} count={customers.data?.length ?? 0} onPage={setPage} />
      {adding && <AddCustomer onClose={() => setAdding(false)} />}
      {selected && <CustomerDrawer customer={selected} onClose={() => setSelectedId("")} />}
    </>
  );
}

function AddCustomer({ onClose }: { onClose: () => void }) {
  const toast = useToast();
  const create = useCreateCustomer();
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  return (
    <FormDialog
      title="Add a customer"
      sub="You can give them an API key next."
      submitLabel="Add customer"
      pending={create.isPending}
      error={create.error}
      onClose={onClose}
      onSubmit={() =>
        create.mutate({ email, org_name: name }, {
          onSuccess: () => {
            toast("Customer added");
            onClose();
          },
        })
      }
    >
      <div className="flex flex-col gap-3.5">
        <Field label="Email">
          <input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} className={inputClass} />
        </Field>
        <Field label="Company (optional)">
          <input value={name} maxLength={255} onChange={(e) => setName(e.target.value)} className={inputClass} />
        </Field>
      </div>
    </FormDialog>
  );
}

function CustomerDrawer({ customer, onClose }: { customer: Customer; onClose: () => void }) {
  const { canOperate } = useMember();
  return (
    <Drawer open onClose={onClose} width={560} header={<h2 className="font-semibold break-words text-ink">{customer.org_name || customer.email}</h2>}>
      <KvRow k="email"><span className="text-sm break-all text-ink">{customer.email}</span></KvRow>
      <KvRow k="customer id"><Mono>{customer.id}</Mono></KvRow>
      <KvRow k="identity check"><StatusPill status={customer.kyc_status} /></KvRow>
      {canOperate && <IdentityCheck key={customer.kyc_status} customer={customer} />}
      {canOperate && <OwnerLink customer={customer} />}
      <Keys customer={customer} />
    </Drawer>
  );
}

function IdentityCheck({ customer }: { customer: Customer }) {
  const toast = useToast();
  const setKyc = useSetKyc();
  const [status, setStatus] = useState<KycStatus>(customer.kyc_status);
  const [note, setNote] = useState("");
  return (
    <form
      className="mt-4 flex flex-wrap items-end gap-2.5"
      onSubmit={(e) => {
        e.preventDefault();
        setKyc.mutate({ id: customer.id, status, note: note.trim() }, { onSuccess: () => toast("Identity check updated") });
      }}
    >
      <Field label="Change to">
        <select value={status} onChange={(e) => setStatus(e.target.value as KycStatus)} className={`${inputClass} py-2 text-sm`}>
          <option value="pending">Pending</option>
          <option value="verified">Verified</option>
          <option value="rejected">Rejected</option>
        </select>
      </Field>
      <div className="min-w-40 flex-1 *:w-full">
        <Field label="Note for the audit log">
          <input value={note} onChange={(e) => setNote(e.target.value)} className={`${inputClass} w-full py-2 text-sm`} />
        </Field>
      </div>
      <Btn type="submit" variant="secondary" className="disabled:opacity-50" disabled={setKyc.isPending || status === customer.kyc_status}>Save</Btn>
      {setKyc.error && <p role="alert" className="w-full text-[0.8125rem] text-err">{setKyc.error.message}</p>}
    </form>
  );
}

/** Opens the account for its owner the first time, or lets them back in. */
function OwnerLink({ customer }: { customer: Customer }) {
  const create = useCreateOwnerLink();
  return (
    <>
      <h3 className="mt-7 mb-2 font-semibold text-ink">Owner&apos;s sign-in</h3>
      {create.data ? (
        <SecretOnce
          label="Shown once"
          headline={`Send this link to ${create.data.email}`}
          body="It works once, for 7 days, and makes whoever opens it an owner. Send it in a private way."
          secret={`${window.location.origin}/join#${create.data.token}`}
          maskPrefixLength={0}
          confirmLabel="I've copied it"
          onDismiss={create.reset}
        />
      ) : (
        <>
          <p className="mb-3 text-[0.8125rem] text-muted">
            Make a link for the owner to choose a password. Use it for an account you added, or for an owner who is locked out.
          </p>
          <Btn variant="secondary" disabled={create.isPending} onClick={() => create.mutate(customer.id)}>Make owner link</Btn>
          {create.error && <p role="alert" className="mt-3 text-[0.8125rem] text-err">{create.error.message}</p>}
        </>
      )}
    </>
  );
}

function Keys({ customer }: { customer: Customer }) {
  const { canOperate } = useMember();
  const keys = useApiKeys(customer.id);
  const create = useCreateKey();
  const [revoking, setRevoking] = useState<ApiKey | null>(null);

  const columns: Column<ApiKey>[] = [
    { header: "Key ID", cell: (k) => <Mono>{middleTruncate(k.id)}</Mono> },
    { header: "For", cell: (k) => (k.environment === "sandbox" ? "Testing" : "Live") },
    { header: "Status", cell: (k) => <StatusPill status={k.active ? "active" : "revoked"} /> },
    {
      header: "Action",
      align: "right",
      cell: (k) => canOperate && k.active && (
        <Btn variant="danger" className="px-3 py-1.5 text-[0.8125rem]" onClick={() => setRevoking(k)}>Revoke</Btn>
      ),
    },
  ];

  return (
    <>
      <h3 className="mt-7 mb-3 font-semibold text-ink">API keys</h3>
      {create.data ? (
        <SecretOnce
          label="Shown once"
          headline="Copy this key now"
          body="Inlet doesn't keep a copy. Send it to the customer in a private way."
          secret={create.data.key}
          maskPrefixLength={14}
          confirmLabel="I've copied it"
          onDismiss={create.reset}
        />
      ) : (
        <>
          <QueryState query={keys} empty={{ title: "No API keys", body: "They need one to connect to Inlet." }}>
            {(rows) => <Table columns={columns} rows={rows} />}
          </QueryState>
          {canOperate && (
            // Everything runs on Stellar's test network, so only test keys are made.
            <Btn className="mt-3" disabled={create.isPending} onClick={() => create.mutate({ user_id: customer.id, environment: "sandbox" })}>
              Create a test key
            </Btn>
          )}
          {create.error && <p role="alert" className="mt-3 text-[0.8125rem] text-err">{create.error.message}</p>}
        </>
      )}
      {revoking && <RevokeKey id={revoking.id} onClose={() => setRevoking(null)} />}
    </>
  );
}

function RevokeKey({ id, onClose }: { id: string; onClose: () => void }) {
  const toast = useToast();
  const revoke = useRevokeKey();
  return (
    <FormDialog
      title="Revoke this key?"
      sub="Anything still using it stops working right away. This can't be undone."
      submitLabel="Revoke key"
      pending={revoke.isPending}
      error={revoke.error}
      onClose={onClose}
      onSubmit={() =>
        revoke.mutate(id, {
          onSuccess: () => {
            toast("Key revoked");
            onClose();
          },
        })
      }
    />
  );
}
