import type { Metadata } from "next";
import { TransfersScreen } from "@/components/screens/transfers";

export const metadata: Metadata = { title: "Transfers" };

export default async function Page({ searchParams }: { searchParams: Promise<{ q?: string | string[] }> }) {
  const { q } = await searchParams;
  const search = typeof q === "string" ? q.trim() : "";
  // A new search starts again from the first page.
  return <TransfersScreen key={search} q={search} />;
}
