"use client";

import { useState } from "react";
import { useMember } from "@/components/providers/member-provider";
import { useToast } from "@/components/providers/toast-provider";
import { FormDialog } from "@/components/ui/form-dialog";
import { Btn, PageHeader } from "@/components/ui/kit";
import { QueryState } from "@/components/ui/query-state";
import { type Column, Mono, Table } from "@/components/ui/table";
import { OnChain } from "@/components/ui/value";
import { useSetTokenApproval, useTokens } from "@/lib/api";
import type { Token } from "@/lib/types";

export function TokensScreen() {
  const { canOperate } = useMember();
  const tokens = useTokens();
  const [selected, setSelected] = useState<Token | null>(null);

  const columns: Column<Token>[] = [
    { header: "Token", cell: (t) => <span className="font-medium text-ink">{t.symbol}</span> },
    {
      header: "Issuer",
      cell: (t) => (t.issuer ? <OnChain kind="account" id={t.issuer} /> : <span className="text-muted">Stellar&apos;s own coin</span>),
    },
    { header: "Transfers", align: "right", cell: (t) => <Mono>{t.transfer_count}</Mono> },
    { header: "Status", cell: (t) => (t.verified ? <span className="text-ok">Approved</span> : <span className="text-err">Not approved</span>) },
    {
      header: "Action",
      align: "right",
      // Without XLM nothing works, so it can't be withdrawn here.
      cell: (t) =>
        canOperate && t.issuer && (
          <Btn variant={t.verified ? "secondary" : "primary"} className="px-3 py-1.5 text-[0.8125rem]" onClick={() => setSelected(t)}>
            {t.verified ? "Withdraw approval" : "Review"}
          </Btn>
        ),
    },
  ];

  return (
    <>
      <PageHeader title="Tokens" sub="Anyone can issue a token with any name. Customers only hear about deposits in tokens you approve." />
      <QueryState query={tokens} empty={{ title: "No tokens yet", body: "New tokens show up when somebody deposits one." }}>
        {(rows) => <Table columns={columns} rows={rows} />}
      </QueryState>
      {selected && <ApprovalDialog token={selected} onClose={() => setSelected(null)} />}
    </>
  );
}

function ApprovalDialog({ token, onClose }: { token: Token; onClose: () => void }) {
  const toast = useToast();
  const setApproval = useSetTokenApproval();
  const approve = !token.verified;
  return (
    <FormDialog
      title={approve ? `Approve this ${token.symbol}?` : `Withdraw approval of ${token.symbol}?`}
      sub={approve
        ? "Only approve it if this is the real issuer. Customers will be told about every deposit in it, including past ones."
        : "Customers won't be told about new deposits in it. Those already announced stay as they are."}
      submitLabel={approve ? "Approve" : "Withdraw approval"}
      pending={setApproval.isPending}
      error={setApproval.error}
      onClose={onClose}
      onSubmit={() =>
        setApproval.mutate({ id: token.id, approved: approve }, {
          onSuccess: () => {
            toast(approve ? `${token.symbol} approved` : "Approval withdrawn");
            onClose();
          },
        })
      }
    >
      <p className="font-mono text-[0.8125rem] break-all text-ink">{token.issuer}</p>
    </FormDialog>
  );
}
