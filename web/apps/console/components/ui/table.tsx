import { cn } from "@/lib/utils";

export interface Column<T> {
  header: string;
  cell: (row: T) => React.ReactNode;
  align?: "right";
}

/** A bordered table that scrolls sideways inside its card on narrow screens. */
export function Table<T extends { id: string }>({
  columns,
  rows,
  onRowClick,
}: {
  columns: Column<T>[];
  rows: T[];
  onRowClick?: (row: T) => void;
}) {
  return (
    <div className="overflow-x-auto rounded-xl border border-hair bg-surface">
      <table className="w-full border-collapse text-left">
        <thead>
          <tr className="border-b border-hair">
            {columns.map((c) => (
              <th
                key={c.header}
                scope="col"
                className={cn(
                  "th-label whitespace-nowrap px-4 py-[11px]",
                  c.align === "right" && "text-right",
                )}
              >
                {c.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr
              key={row.id}
              onClick={onRowClick && (() => onRowClick(row))}
              className={cn(
                "border-b border-hair transition-colors last:border-b-0 hover:bg-[var(--hover)]",
                onRowClick && "cursor-pointer",
              )}
            >
              {columns.map((c) => (
                <td
                  key={c.header}
                  className={cn(
                    "whitespace-nowrap px-4 py-[13px] text-[0.8125rem]",
                    c.align === "right" && "text-right",
                  )}
                >
                  {c.cell(row)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** Monospace on-chain value. */
export function Mono({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <span className={cn("font-mono text-[0.8125rem] tabular-nums text-ink", className)}>
      {children}
    </span>
  );
}
