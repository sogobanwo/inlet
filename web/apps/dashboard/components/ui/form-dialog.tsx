"use client";

import { Dialog } from "./dialog";
import { Btn } from "./kit";

/** A dialog around one form, with its pending and failed states. */
export function FormDialog({
  title,
  sub,
  submitLabel,
  pending,
  error,
  onSubmit,
  onClose,
  children,
}: {
  title: string;
  sub: string;
  submitLabel: string;
  pending: boolean;
  error: Error | null;
  onSubmit: () => void;
  onClose: () => void;
  children?: React.ReactNode;
}) {
  return (
    <Dialog open onClose={onClose} title={title} sub={sub} width={440}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          onSubmit();
        }}
      >
        {children}
        {error && (
          <p role="alert" className="mt-3 text-[0.8125rem] text-err">
            {error.message}
          </p>
        )}
        <div className="mt-5 flex justify-end gap-2.5">
          <Btn variant="secondary" onClick={onClose}>
            Cancel
          </Btn>
          <Btn type="submit" disabled={pending}>
            {pending ? "Working…" : submitLabel}
          </Btn>
        </div>
      </form>
    </Dialog>
  );
}
