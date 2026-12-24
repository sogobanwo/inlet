import type { Metadata } from "next";
import { ReconciliationContent } from "@/components/reconciliation/reconciliation-content";

export const metadata: Metadata = { title: "Reconciliation" };

export default function ReconciliationPage() {
  return <ReconciliationContent />;
}
