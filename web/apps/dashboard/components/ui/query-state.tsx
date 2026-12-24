import type { UseQueryResult } from "@tanstack/react-query";
import { Btn, SkeletonRows, StateCard } from "./kit";

/** Loading, failure and empty states for a list, then its rows. */
export function QueryState<T>({
  query,
  empty,
  children,
}: {
  query: UseQueryResult<T[]>;
  empty: { title: string; body: string; action?: React.ReactNode };
  children: (rows: T[]) => React.ReactNode;
}) {
  if (query.isPending) return <SkeletonRows />;
  if (!query.data) {
    return (
      <StateCard
        title="Couldn't load this"
        body={query.error?.message ?? "Something went wrong."}
        action={
          <Btn variant="secondary" onClick={() => query.refetch()}>
            Try again
          </Btn>
        }
      />
    );
  }
  if (query.data.length === 0) return <StateCard {...empty} />;
  return children(query.data);
}
