"use client";

import { useState } from "react";
import { useEnv } from "@/components/providers/env-provider";
import { Dialog } from "@/components/ui/dialog";
import { FormDialog } from "@/components/ui/form-dialog";
import { Btn, Field, inputClass } from "@/components/ui/kit";
import { useFindDeposit } from "@/lib/api";
import { TransferTable } from "./transfer-table";

/** Recovers a deposit that never appeared, from its transaction hash. */
export function FindDeposit() {
  const { readOnly } = useEnv();
  const find = useFindDeposit();
  const [open, setOpen] = useState(false);
  const [hash, setHash] = useState("");

  if (readOnly) return null;

  const close = () => setOpen(false);
  const start = () => {
    find.reset();
    setHash("");
    setOpen(true);
  };

  return (
    <>
      <Btn variant="secondary" onClick={start}>
        Find a deposit
      </Btn>

      {open && !find.data && (
        <FormDialog
          title="Find a deposit"
          sub="If a payment never appeared here, look it up on Stellar by its transaction hash."
          submitLabel="Find deposit"
          pending={find.isPending}
          error={find.error}
          onSubmit={() => find.mutate(hash.trim())}
          onClose={close}
        >
          <Field label="Transaction hash">
            <input
              value={hash}
              onChange={(e) => setHash(e.target.value)}
              required
              autoFocus
              autoComplete="off"
              spellCheck={false}
              placeholder="64 characters"
              className={`${inputClass} font-mono text-[0.8125rem]`}
            />
          </Field>
        </FormDialog>
      )}

      {open && find.data && (
        <Dialog
          open
          onClose={close}
          title={find.data.status === "credited" ? "Deposit found" : "Sent for review"}
          sub={
            find.data.status === "credited"
              ? "It's recorded and credited to your route."
              : "The payment is recorded, but its memo doesn't show whose it is. Inlet staff will review it."
          }
          width={find.data.status === "credited" ? 720 : 440}
        >
          {find.data.status === "credited" && <TransferTable rows={find.data.data} />}
          <div className="mt-5 flex justify-end">
            <Btn onClick={close}>Done</Btn>
          </div>
        </Dialog>
      )}
    </>
  );
}
