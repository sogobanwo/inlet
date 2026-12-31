import { PAGE_SIZE } from "@/lib/api";
import { Btn } from "./kit";

/** Newer and Older. `count` is how many rows this page got. */
export function Pager({ page, count, onPage }: { page: number; count: number; onPage: (page: number) => void }) {
  if (page === 0 && count < PAGE_SIZE) return null;
  return (
    <div className="flex items-center justify-end gap-2.5">
      <Btn variant="secondary" className="disabled:opacity-40" disabled={page === 0} onClick={() => onPage(page - 1)}>Newer</Btn>
      <Btn variant="secondary" className="disabled:opacity-40" disabled={count < PAGE_SIZE} onClick={() => onPage(page + 1)}>Older</Btn>
    </div>
  );
}
