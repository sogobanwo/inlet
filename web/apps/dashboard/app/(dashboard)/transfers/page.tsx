import type { Metadata } from "next";
import { TransfersContent } from "@/components/transfers/transfers-content";

export const metadata: Metadata = { title: "Transfers" };

export default async function TransfersPage({
  searchParams,
}: {
  searchParams: Promise<{ memo?: string }>;
}) {
  const { memo = "" } = await searchParams;
  // Keyed, so a new search from the top bar replaces the current one.
  return <TransfersContent key={memo} initialMemo={memo} />;
}
