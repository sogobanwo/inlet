import type { Metadata } from "next";
import { TransfersContent } from "@/components/transfers/transfers-content";

export const metadata: Metadata = { title: "Transfers" };

export default async function TransfersPage({
  searchParams,
}: {
  searchParams: Promise<{ q?: string }>;
}) {
  const { q } = await searchParams;
  return <TransfersContent initialQuery={q ?? ""} />;
}
